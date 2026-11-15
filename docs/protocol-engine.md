# 3×3 跨协议 IR 转换与零分配流式编解码实现指南

本文档规定 `backend/internal/protocol` 模块的完整实现方案。该模块属于第 1 层纯协议计算核（零外部 I/O 依赖），负责 **OpenAI Chat Completions**、**OpenAI Responses**、**Anthropic Messages** 三种协议在请求、同步响应、错误信封与 SSE 流式事件上的 **3×3 双向无损互转**，并承担数据面大体积 JSON 零拷贝切片与字节级 SSE 帧处理职责。

---

## 1. 设计目标与硬性正确性原则

1. **同时保证字段完整性与序列顺序正确性**：会话历史数组（`messages`、`input`）与内容块数组（`content`、`output`）的元素相对位置承载关键上下文语义。任何 Adapter **严禁按内容类型分类重排**（例如严禁先把全部文本拼到前面再输出工具调用或思考块）。
2. **严禁静默丢弃与隐式猜测**：未知的入站 JSON 字段或目标协议不支持的能力必须显式返回 `400 invalid_request`，不得静默忽略或凑出一个语义有损的上游请求。
3. **热路径零反射、零 DOM 树**：入站请求解析与流式帧转换直接在 UTF-8 `[]byte` 上通过手写游标完成，禁止在请求转发与 SSE 热路径使用 `encoding/json` 反射解析到 `map[string]any`。

---

## 2. 协议枚举、路径拼接与 19 项能力矩阵（`CapabilityRegistry`）

### 2.1 协议标识与上下游 URL 路径约定

| 协议常量 (`Protocol`) | 数据库 / Wire 标识 | 网关入站路径 | 上游相对路径（拼接在规范化 `provider.base_url` 之后） |
|---|---|---|---|
| `ProtocolOpenAIChat` | `openai_chat` | `/v1/chat/completions` | `/chat/completions` |
| `ProtocolOpenAIResponses` | `openai_responses` | `/v1/responses` | `/responses` |
| `ProtocolAnthropicMessages` | `anthropic_messages` | `/v1/messages` | `/messages` |

> **上游 URL 拼接防重复规则**：管理端写入 `provider.base_url` 时会去除尾部 `/`，且当 URL 路径为空或仅 `/` 时自动规范化追加 `/v1`（例如 `https://api.openai.com` $\rightarrow$ `https://api.openai.com/v1`；带自定义前缀如 `https://proxy.example.com/openai/v1` 则原样保留并去尾斜杠）。因此网关拼接上游完整地址时**固定为 `route.BaseURL + protocol.UpstreamPath()`**（不含 `/v1`），彻底避免拼出 `/v1/v1/...`。

### 2.2 协议默认能力表

| 能力项 (`Capability`) | `openai_chat` | `openai_responses` | `anthropic_messages` |
|---|:---:|:---:|:---:|
| `TEXT` / `IMAGE` / `TOOL_CALL` / `TOOL_RESULT` | 支持 | 支持 | 支持 |
| `STREAMING` / `USAGE` / `PARALLEL_TOOL_CALLS` / `TOOL_CHOICE_REQUIRED` | 支持 | 支持 | 支持 |
| `FILE`（文档/文件块） | **不支持** | 支持 | 支持 |
| `THINKING`（思考 / 推理块） | **不支持** | 支持 | 支持 |
| `REFUSAL`（结构化拒答块） | 支持 | 支持 | **不支持** |
| `DEVELOPER_ROLE`（`developer` 角色） | 支持 | 支持 | **不支持** |
| `STATE_PREVIOUS_RESPONSE_ID` / `STATE_STORE` / `STATE_BACKGROUND` | **不支持** | 支持 | **不支持** |
| `HOSTED_WEB_SEARCH` / `FILE_SEARCH` / `COMPUTER_USE` / `CODE_INTERPRETER` | 默认关闭 | 按模型配置开启 | 按模型配置开启 |

- **模型级能力收敛规则**：最终有效能力集合 = `协议默认能力 ∩ ProviderModel.capabilities_json`（当模型配置显式声明能力子集时取交集，未声明时继承协议默认能力）。

---

## 3. Canonical IR Go 数据结构规范

### 3.1 零拷贝 JSON 文本切片（`RawText`）

针对长上下文请求（如 100k tokens / 400 KiB JSON），消息正文通常原封不动转发至上游。定义 `RawText` 避免“UTF-8 解义 $\rightarrow$ 堆分配 `string` $\rightarrow$ JSON 重新转义”的双倍 CPU 与内存开销：

```go
// RawText 表示一个合法的 JSON 字符串值。
// 当 raw != nil 时，raw 直接引用入站请求 []byte 中已通过 RFC 8259 转义校验与 UTF-8 校验的引号内字节切片（不含首尾双引号）。
type RawText struct {
    raw []byte
    str string
}

func RawTextFromValidatedSlice(escapedInner []byte) RawText { return RawText{raw: escapedInner} }
func RawTextFromString(s string) RawText                    { return RawText{str: s} }

// WriteJSONString 直接向出站缓冲写入带双引号的合法 JSON 字符串。
func (t RawText) WriteJSONString(dst []byte) []byte {
    if t.raw != nil {
        dst = append(dst, '"')
        dst = append(dst, t.raw...)
        dst = append(dst, '"')
        return dst
    }
    return AppendEscapedJSONString(dst, t.str)
}
```

- **多段拼接优化（`WriteConcatJSONString`）**：当需要将同一消息内多个连续 `RawText` 合并写出为一个 JSON 字符串字段时，若所有分段均为 `raw != nil`，直接输出 `"` + 依次 `append(dst, seg.raw...)` + `"`（合法转义的 JSON 字符串内部字节序列在拼接上具有封闭性），仅在混有物化 `str` 时回退常规转义拼接。
- **按需物化**：仅在需要字符级处理（如兜底 Token 估算）时解码 `raw`；对于纯 ASCII 无 `\` 转义的切片，`string(t.raw)` 即等价于解义结果。

### 3.2 核心请求、消息与内容块类型

```go
type Role uint8
const (
    RoleSystem Role = iota + 1
    RoleDeveloper
    RoleUser
    RoleAssistant
    RoleTool
)

type ContentType uint8
const (
    ContentText ContentType = iota + 1
    ContentImage
    ContentFile
    ContentToolCall
    ContentToolResult
    ContentThinking
    ContentRefusal
)

// ThinkingSource 区分不同协议私有的不透明思考回放结构，严禁跨协议混用。
type ThinkingSource uint8
const (
    ThinkingSourceNone ThinkingSource = iota
    ThinkingSourceAnthropic
    ThinkingSourceOpenAIResponses
)

type ThinkingReplay struct {
    Source ThinkingSource
    // Anthropic 专用不透明签名
    Signature string
    // OpenAI Responses 专用 reasoning item 回放结构
    ID               string
    Summary          []string
    Content          []string // nil 表示缺省，非 nil 保留显式数组
    EncryptedContent string   // 空字符串表示缺省或 null
    Status           string   // "", "in_progress", "completed", "incomplete"
}

// ContentBlock 采用扁平 Tagged Struct（避免海量 interface 装箱逃逸到堆）。
type ContentBlock struct {
    Type       ContentType
    Text       RawText        // ContentText, ContentRefusal
    Media      MediaSource    // ContentImage, ContentFile
    Detail     string         // ContentImage ("auto"/"low"/"high")
    Filename   string         // ContentFile
    ToolCallID string         // ContentToolCall, ContentToolResult
    ToolName   string         // ContentToolCall
    Arguments  []byte         // ContentToolCall: 已校验的原始 JSON 对象字节
    SubBlocks  []ContentBlock // ContentToolResult: 仅允许 TEXT / IMAGE / FILE
    IsError    bool           // ContentToolResult
    Thinking   string         // ContentThinking 可读文本
    Replay     ThinkingReplay // ContentThinking 回放凭证
}

type Message struct {
    Role    Role
    Content []ContentBlock
}

type State struct {
    PreviousResponseID string
    Store              *bool
    Background         *bool
}

type Request struct {
    Model             string
    Messages          []Message
    Instructions      *string // 请求级顶层指令；nil 表示未设置，非 nil 保留空字符串 ""
    Stream            bool
    IncludeUsage      bool    // 下游客户端是否要求返回流式 usage
    MaxTokens         *int
    Temperature       *float64
    TopP              *float64
    Stop              []string
    Tools             []Tool
    ToolChoice        ToolChoice
    ParallelToolCalls *bool
    State             State
}
```

### 3.3 流式事件集、校验器与轻量写出上下文

```go
// StreamWriteContext 在收到上游 200 响应头后即替代完整 *Request 供下游流写出器持有，
// 从而在进入长时 SSE 流前彻底释放对入站请求切片与 Request 结构的引用。
type StreamWriteContext struct {
    Model        string
    IncludeUsage bool
}

type StreamEventKind uint8
const (
    EventResponseStart StreamEventKind = iota + 1
    EventMessageStart
    EventContentBlockStart
    EventContentBlockDelta
    EventContentBlockStop
    EventToolInputDelta
    EventThinkingSignatureDelta
    EventThinkingBlockCompleted // 替换 ContentBlockStart 携带的初始临时 Replay 数据
    EventUsage
    EventResponseCompleted
    EventError
)
```

`StreamEventValidator` 对每条流强制维护两条状态机契约：
1. `EventUsage` 在整条流中最多出现 **1 次**（重复出现立即判定上游协议异常）；
2. `EventResponseCompleted` 或 `EventError` 为**终态事件**，终态之后不得再发出任何事件，且正常流结束时必须已到达终态。

---

## 4. 五大跨协议转换语义与实现算法

### 4.1 工具结果与混合用户消息的对称合并/拆分

- **IR 构造不变量**（`NewMessage` 强制校验）：
  - `RoleTool` 消息必须非空，且**只能**包含 `ContentToolResult` 块；
  - `RoleUser` 消息允许在开头包含零个或多个 `ContentToolResult` 块，其后跟随普通内容块；**严禁在普通内容块之后出现 `ContentToolResult`**；
  - 其他角色消息严禁包含 `ContentToolResult`。
- **写往 Anthropic（`GroupToolTurns(msgs []Message) []Message`）**：
  1. 将相邻的 `RoleAssistant` 消息片段合并为单条 `RoleAssistant` 消息（保持块顺序）；
  2. 将连续的 `RoleTool` 消息块顺序拼接；若紧邻的下一条消息是**不含 `ContentToolResult` 的纯普通 `RoleUser` 消息**，将其内容块追加在工具结果之后，合成单条 `RoleUser` 消息 `[tool_result(A), tool_result(B), text("继续")]`；
  3. 绝不跨越 `RoleAssistant` 边界，也不合并两条原本已各自包含工具结果的混合 `RoleUser` 消息。
- **写往 OpenAI Chat / Responses（`SplitToolResults(msg Message) []Message`）**：
  - 遍历包含工具结果的 `RoleUser` 或多结果 `RoleTool` 消息：为每个 `ContentToolResult` 按原顺序生成一条单块 `RoleTool` 消息（Chat 写出为 `role: "tool"`，Responses 写出为 `type: "function_call_output"`），末尾剩余的普通块（若有）生成一条紧随其后的 `RoleUser` 消息。

### 4.2 Thinking / Reasoning 加密回放隔离

1. **Anthropic 来源（`ThinkingSourceAnthropic`）**：保存 `thinking` 文本与 `signature`。流式增量通过 `EventThinkingSignatureDelta` 传递签名片段。
2. **OpenAI Responses 来源（`ThinkingSourceOpenAIResponses`）**：完整保存 `id`、有序 `summary` 数组、可选 `content` 数组、`encrypted_content` 与 `status`。即使 `summary` 为空但存在 `encrypted_content`，也必须保留为一个 `ContentThinking` 块；可读文本 `Thinking` 由 `strings.Join(Summary, "") + strings.Join(Content, "")` 派生。流式读取时在 `response.output_item.added` 发出带初始元数据的 `EventContentBlockStart`，在 `response.output_item.done` 取得最终 `encrypted_content` 并发出 `EventThinkingBlockCompleted`。
3. **跨协议边界检查**：Anthropic 请求写出器遇到 `ThinkingSourceOpenAIResponses` 回放块、或 Responses 请求写出器遇到 `ThinkingSourceAnthropic` / 无回放元数据的思考块时，**必须立即返回 `400 invalid_request`**，严禁将 Claude 签名塞入 `encrypted_content` 或伪造空回放项。

### 4.3 请求级 `Instructions` 与历史消息分离

- OpenAI Responses 顶层 `instructions` 读入 `Request.Instructions`，而 `input` 数组内的 `system` / `developer` 项保留各自角色与历史位置存入 `Request.Messages`。
- 当目标协议为无状态的 `openai_chat` 或 `anthropic_messages` 时：
  - 若 `Request.Instructions != nil` 且 `Request.State.PreviousResponseID != ""`，直接返回 `400 invalid_request`（无状态协议无法表达有状态续接下的单次覆盖指令语义）；
  - 否则通过 `MessagesWithInstructions()` 在消息序列最前方投影插入一条 `RoleSystem` 消息（Chat 写出为首条 `system` message，Anthropic 提取为顶层 `system` 文本块前缀）；
- 当入站协议未提供 `max_tokens` 而目标协议为必填 `max_tokens` 的 `anthropic_messages` 时，自动填充默认值 `4096`。

### 4.4 Assistant 混合内容有序投影（Responses `output_index` 规则）

OpenAI Responses 将助手输出拆分为并列的 `reasoning`、`message`、`function_call` 顶层 item。同步与流式写出器**必须共用同一套切分算法**：
- 按顺序遍历助手内容块：
  - 遇到 `ContentText` 或 `ContentRefusal`：若当前没有打开的 `message` item，则分配新 `output_index` 与新 `msg_...` ID 开启一个 `message` item；相邻的 `Text` 与 `Refusal` 作为有序 `content` part 追加到当前 `message` item 内；
  - 遇到 `ContentThinking` 或 `ContentToolCall`：若当前有打开的 `message` item，**先封口结束当前 `message` item**，再分配下一个 `output_index` 输出独立的 `reasoning` 或 `function_call` item；后续若再出现文本块，则开启全新的 `message` item。

### 4.5 四桶无重叠 Token 用量归一化与反向还原公式

IR `Usage` 中的四个计费字段定义为**互不重叠（Non-Overlapping）**的净值桶：
- `InputTokens`：**未命中缓存**的常规输入 Token 数；
- `CacheReadTokens`：命中缓存读取的输入 Token 数；
- `CacheWriteTokens`：新建写入缓存的输入 Token 数；
- `OutputTokens`：总输出 Token 数（包含推理/思考输出 Token，`ReasoningTokens` 仅作展示明细附属，不单独二次计费）。

由于 OpenAI Wire 协议的 `prompt_tokens` / `input_tokens` **包含** `cached_tokens`，而 Anthropic Wire 协议的 `input_tokens` **不包含**缓存 Token，三协议 Adapter 必须严格执行下表对称换算：

| 协议 | 上游 Wire $\rightarrow$ IR `Usage`（读取归一化） | IR `Usage` $\rightarrow$ 下游 Wire（写出还原） |
|---|---|---|
| **Anthropic Messages** | `Input = input_tokens`<br/>`CacheRead = cache_read_input_tokens`<br/>`CacheWrite = cache_creation_input_tokens`<br/>`Output = output_tokens`<br/>`Reasoning = 0` | `input_tokens = Input`<br/>`cache_read_input_tokens = CacheRead`<br/>`cache_creation_input_tokens = CacheWrite`<br/>`output_tokens = Output` |
| **OpenAI Chat** | `cached = prompt_tokens_details.cached_tokens`<br/>**`Input = max(0, prompt_tokens - cached)`**<br/>`CacheRead = cached`<br/>`CacheWrite = 0`<br/>`Output = completion_tokens`<br/>`Reasoning = completion_tokens_details.reasoning_tokens` | `prompt_total = Input + CacheRead + CacheWrite`<br/>`prompt_tokens = prompt_total`<br/>`completion_tokens = Output`<br/>`total_tokens = prompt_total + Output`<br/>`prompt_tokens_details.cached_tokens = CacheRead` (若 `>0`)<br/>`completion_tokens_details.reasoning_tokens = Reasoning` (若 `>0`) |
| **OpenAI Responses** | `cached = input_tokens_details.cached_tokens`<br/>**`Input = max(0, input_tokens - cached)`**<br/>`CacheRead = cached`<br/>`CacheWrite = 0`<br/>`Output = output_tokens`<br/>`Reasoning = output_tokens_details.reasoning_tokens` | `input_total = Input + CacheRead + CacheWrite`<br/>`input_tokens = input_total`<br/>`output_tokens = Output`<br/>`total_tokens = input_total + Output`<br/>`input_tokens_details.cached_tokens = CacheRead` (若 `>0`)<br/>`output_tokens_details.reasoning_tokens = Reasoning` (若 `>0`) |

---

## 5. 流式 JSON 游标与字节级 SSE 编解码实现方法

### 5.1 零分配 UTF-8 JSON 游标（`Utf8Cursor`）

在 `backend/internal/protocol/jsonx` 中实现基于 `[]byte` 偏移索引的单遍扫描器：
1. **字段名零分配匹配**：读取对象键名切片 `keyBytes`（若不含 `\` 转义直接取原切片），在 Go `switch string(keyBytes)` 中匹配已知字段。Go 编译器对 `switch string(b)` 与 `map[string]V` 查找做了专门优化，**不会在堆上分配 `string`**。
2. **必填与未知字段位掩码校验**：每个 JSON 对象结构为合法字段编号 `0..N-1`：
   - 匹配到未在 `switch` 中列出的键名 $\rightarrow$ 立即返回 `ErrInvalidRequest("unknown field ...")`；
   - `seenMask |= 1 << fieldIdx`，结束对象 `}` 时校验 `(seenMask & requiredMask) == requiredMask`。
3. **`ReadRawText()` 原地转义校验**：遇到 `"` 后顺序扫描字节：
   - 普通 ASCII `0x20..0x7E`（除 `"` 与 `\`）单字节快速推进；
   - 遇到 `\` 校验合法转义符（`\"`, `\\`, `\/`, `\b`, `\f`, `\n`, `\r`, `\t` 或 `\u` 后接 4 位十六进制数，高代理 `\uD800..\uDBFF` 必须紧跟低代理 `\uDC00..\uDFFF`）；
   - 遇到 `>= 0x80` 字节按 RFC 3629 多字节序列规则原地校验合法 UTF-8；
   - 遇到闭合 `"` 直接返回 `RawTextFromValidatedSlice(src[innerStart:pos])`，**全程 0 次堆内存分配**。

### 5.2 字节级增量 SSE 解码器（`SseDecoder`）与帧写出器（`SseWriter`）

- **`SseDecoder` 实现要点**：
  - 维护跨 `Read` 块的 UTF-8 多字节余数状态机（`utf8Remaining`、`utf8MinNext`、`utf8MaxNext`），在扫描 `\r` / `\n` 的同时完成完整 RFC 3629 校验（非法字节立即中断流并返回协议错误）。
  - **单包零拷贝快路径**：当 `lineBuf` 为空且当前输入 `chunk` 内已找到换行符时，直接在 `chunk[start:end]` 上解析 `event:`、`data:`、`id:`、`retry:`，无需拷入 `lineBuf`；处理 `\r\n` 跨两个 TCP 包边界时通过 `lastWasCR bool` 标志消去拆包后的前导 `\n`。
  - **多行 `data:` 与零分配回调**：单帧只有一行 `data:` 且未跨包时，空行触发分发直接将切片传入 `type FrameConsumer func(event []byte, data []byte) error`（多行 `data:` 则在 `dataBuf` 中以 `\n` 连接）；回调返回后即复用缓冲。
  - **防长流内存膨胀**：若某帧携带超大单行（如巨型 Tool Arguments）导致 `lineBuf` 或 `dataBuf` 容量超过 `64 KiB`，在该帧分发完毕后主动丢弃大数组并重置为 `1 KiB` 初始切片。
- **`SseWriter` 实现要点**：
  - 预先将所有固定帧头编译为包级 `[]byte` 常量（如 `var prefixAnthropicBlockDelta = []byte("event: content_block_delta\ndata: ")`、`var frameOpenAIDone = []byte("data: [DONE]\n\n")`）；
  - `StreamWriter.WriteEvent(ev StreamEvent, dst []byte) []byte` 直接向每流复用的 `outBuf` 追加 `帧头常量 + JSON 字节 + "\n\n"`，同一上游 TCP 读块触发的所有事件全部写入同一个 `outBuf`，最后由网关层执行一次 `ResponseWriter.Write(outBuf)` + `ResponseController.Flush()`。
