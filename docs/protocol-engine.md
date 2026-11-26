# 3×3 跨协议 IR 转换与零分配流式编解码实现指南

本文档规定 `backend/internal/protocol` 模块的完整实现方案。该模块属于第 1 层纯协议计算核（零外部 I/O 依赖），负责 **OpenAI Chat Completions**、**OpenAI Responses**、**Anthropic Messages** 三种协议在请求、同步响应、错误信封与 SSE 流式事件上的 **3×3 双向无损互转**，并承担数据面大体积 JSON 零拷贝切片与字节级 SSE 帧处理职责。

---

## 1. 设计目标与硬性正确性原则

1. **同时保证字段完整性与序列顺序正确性**：会话历史数组（`messages`、`input`）与内容块数组（`content`、`output`）的元素相对位置承载关键上下文语义。任何 Adapter **严禁按内容类型分类重排**（例如严禁先把全部文本拼到前面再输出工具调用或思考块）。
2. **严禁静默丢弃与隐式猜测**：未知的入站 JSON 字段或目标协议不支持的能力必须显式返回 `400 invalid_request`，不得静默忽略或凑出一个语义有损的上游请求。
3. **热路径零反射、零 DOM 树**：入站请求解析与流式帧转换直接在 UTF-8 `[]byte` 上通过手写游标完成，禁止在请求转发与 SSE 热路径使用 `encoding/json` 反射解析到 `map[string]any`。

### 1.1 源码布局

协议包保持单一 Go package，文件边界对应转换职责：

- `adapter.go` 只负责公共入口和协议选择；
- `*_request.go`、`*_response.go` 和 `*_stream.go` 分别负责三协议的请求、同步响应和 SSE wire 编解码；
- `ir_message.go`、`ir_request.go`、`ir_output.go`、`ir_usage.go`、`ir_response.go` 和 `stream_ir.go` 维护 canonical IR 及流装配；
- `error_projection.go`、`stateless.go`、`stream_lifecycle.go` 和 `projection_helpers.go` 维护跨协议规则；
- `capability_types.go`、`capability_json.go` 和 `capability_validation.go` 维护能力矩阵和请求校验。

文件拆分保持内部函数和公共入口不变，便于按职责定位回归测试和协议字段规则。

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
| `STATE_PREVIOUS_RESPONSE_ID` / `STATE_STORE` / `STATE_BACKGROUND` | **不支持** | **不支持** | **不支持** |
| `HOSTED_WEB_SEARCH` / `FILE_SEARCH` / `COMPUTER_USE` / `CODE_INTERPRETER` | 范围外 | 范围外 | 范围外 |

- **模型级能力收敛规则**：最终有效能力集合 = `协议默认能力 ∩ ProviderModel.capabilities_json`。无状态范围外的能力不会通过 JSON 配置重新启用。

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
    Arguments  []byte         // ContentToolCall 参数字符串字节，Anthropic input 另校验为 JSON 对象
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
  - `previous_response_id`、`store: true` 和 `background: true` 均返回 unsupported capability；显式 false 可接受；
  - 通过 `MessagesWithInstructions()` 在消息序列最前方投影插入一条 `RoleSystem` 消息（Chat 写出为首条 `system` message，Anthropic 提取为顶层 `system` 文本块前缀）；
- 写出 OpenAI Responses 时总是显式设置 `store: false`，阻止 API 默认存储生成响应；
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
| **Anthropic Messages** | `Input = input_tokens`<br/>`CacheRead = cache_read_input_tokens`<br/>`CacheWrite = cache_creation_input_tokens`<br/>`Output = output_tokens`<br/>`Reasoning = output_tokens_details.thinking_tokens` | `input_tokens = Input`<br/>`cache_read_input_tokens = CacheRead`<br/>`cache_creation_input_tokens = CacheWrite`<br/>`cache_creation` 的 5 分钟与 1 小时分桶仅在 Messages 内保留<br/>`output_tokens = Output`<br/>`output_tokens_details.thinking_tokens = Reasoning` (若 `>0`) |
| **OpenAI Chat** | `cached = prompt_tokens_details.cached_tokens`<br/>`written = prompt_tokens_details.cache_write_tokens`<br/>**`Input = max(0, prompt_tokens - cached - written)`**<br/>`CacheRead = cached`<br/>`CacheWrite = written`<br/>`Output = completion_tokens`<br/>`Reasoning = completion_tokens_details.reasoning_tokens` | `prompt_total = Input + CacheRead + CacheWrite`<br/>`prompt_tokens = prompt_total`<br/>`completion_tokens = Output`<br/>`total_tokens = prompt_total + Output`<br/>`prompt_tokens_details.cached_tokens = CacheRead` (若 `>0`)<br/>`prompt_tokens_details.cache_write_tokens = CacheWrite` (若 `>0`)<br/>`completion_tokens_details.reasoning_tokens = Reasoning` (若 `>0`) |
| **OpenAI Responses** | `cached = input_tokens_details.cached_tokens`<br/>`written = input_tokens_details.cache_write_tokens`<br/>**`Input = max(0, input_tokens - cached - written)`**<br/>`CacheRead = cached`<br/>`CacheWrite = written`<br/>`Output = output_tokens`<br/>`Reasoning = output_tokens_details.reasoning_tokens` | `input_total = Input + CacheRead + CacheWrite`<br/>`input_tokens = input_total`<br/>`output_tokens = Output`<br/>`total_tokens = input_total + Output`<br/>`input_tokens_details.cached_tokens = CacheRead`<br/>`input_tokens_details.cache_write_tokens = CacheWrite`<br/>`cache_write_tokens_details` 的 30 分钟与 12 小时分桶仅在 Responses 内保留<br/>`output_tokens_details.reasoning_tokens = Reasoning`（必需字段，零值也写出） |

---

### 4.6 协议转换分析与验证关注点

本节汇总无状态协议转换的边界和核查结果。每项由代码、官方文档和测试共同约束，后续协议扩展沿用同一核查清单。测试样本应以官方协议、客户端实现和相关开源项目的实际实现为依据。

1. **对象字段顺序和数组顺序** JSON 对象中的 `type`、`role` 等判别字段可能出现在其他字段之后，解析结果应独立于对象字段顺序。消息、内容块、工具调用和工具结果的数组顺序承载语义，需要验证转换前后保持一致。
2. **协议能力与空值** 跨协议可能无法表达 `include`、推理配置、引用、缓存控制、概率数据或停止详情。要逐字段区分缺省、`null`、空数组、空对象和非空值的官方语义，对无法完整表达的内容明确报错，避免静默丢失。
3. **工具调用** Chat 和 Responses 的函数参数以字符串传递，可能为空或在流中尚未完整。Anthropic 的工具输入使用 JSON 对象。需要检查完整参数的转换、流式分片、工具调用与结果的关联，以及 `strict` 的省略、`null` 和布尔值在目标协议中的默认行为。参考 [OpenAI Chat 请求类型](https://github.com/openai/openai-python/blob/main/src/openai/types/chat/completion_create_params.py) 和 [Anthropic 工具调用](https://platform.claude.com/docs/en/agents-and-tools/tool-use/handle-tool-calls)。
4. **混合内容和内联媒体** 文本、推理、拒绝、工具调用及工具结果可能交错出现。应验证协议间拆分或合并时的边界与顺序，并覆盖内联图片、文件及工具结果中的多模态内容。目标格式不能完整承载时需要明确处理。
5. **流式时序和终止** 工具参数可能分片到达，多个工具调用的增量可能交错。内容块开始、增量、结束、停止原因和最终终止事件需要一致。还要覆盖缺失终止事件、未知事件、错误事件，以及响应开始后才发现参数无法转换的情况。参考 [Anthropic 流式消息](https://platform.claude.com/docs/en/build-with-claude/streaming)。
6. **用量口径** 按各协议定义核对输入、输出、缓存读取、缓存写入和推理 token，避免重复计数。流中可能出现多份累计用量，最终用量也可能在包含停止原因的片段之后到达。缓存时长、托管工具等明细也需要验证能否保留。参考 [OpenAI 提示缓存用量](https://developers.openai.com/api/docs/guides/prompt-caching) 和 [Responses 用量类型](https://github.com/openai/openai-python/blob/main/src/openai/types/responses/response_usage.py)。
7. **Codex 请求字段** Responses 请求解码器保留 `include`、`reasoning`、`text`、`service_tier`、`prompt_cache_key`、`prompt_cache_options`、`client_metadata`、`stream_options`、`metadata`、`safety_identifier`、`prompt_cache_retention` 和 `truncation`。同协议写出保留 JSON 值；跨协议只有在目标协议具备已验证的等价表示时才能编码，否则返回能力错误。OpenAI 官方文档说明 `include: ["reasoning.encrypted_content"]` 可让无状态 Responses 请求回放 reasoning item，因此该字段不能被静默丢弃。字段列表依据 [Responses create parameters](https://developers.openai.com/api/reference/resources/responses/methods/create)，Codex 字段依据 [Codex Responses 请求类型](https://github.com/openai/codex/blob/main/codex-rs/codex-api/src/common.rs)。
8. **停止原因与失败详情** 正常结束、token 上限、工具调用、拒绝和失败可能携带不同详情。同步响应及流式终止事件均需验证停止原因、错误详情和用量的处理。参考 [Anthropic 停止原因](https://platform.claude.com/docs/en/build-with-claude/handling-stop-reasons) 和 [Responses 失败事件类型](https://github.com/openai/openai-python/blob/main/src/openai/types/responses/response_failed_event.py)。
9. **无状态请求** 分别核对 `store`、`background` 和 `previous_response_id` 的语义，以及顶层 `instructions` 与历史消息中的 system、developer 消息。用户输入中的内联文件应在支持的目标协议中保留其内容和关联元数据。
10. **开源 Chat 兼容性** 分别依据 vLLM、SGLang 和 llama.cpp 的官方规范或实现验证工具调用、推理字段、流式用量和终止行为。对扩展字段逐项确认支持范围，兼顾兼容性与语义保持。参考 [vLLM Chat 实现](https://github.com/vllm-project/vllm/blob/main/vllm/entrypoints/openai/chat_completion/serving.py)、[SGLang Chat 实现](https://github.com/sgl-project/sglang/blob/main/python/sglang/srt/entrypoints/openai/serving_chat.py) 和 [llama.cpp 服务器](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md)。

验证应覆盖同协议往返、各方向跨协议转换、对象字段顺序变化、流式分片边界，以及目标协议无法表达时的报错。依据官方资料补充回归测试和模糊测试。

### 4.7 无状态协议核查结果

- 已修复 OpenAI 工具调用参数被按对象解析后改写的问题。Chat 与 Responses 的 `arguments` 按字符串原样保留，覆盖空字符串、空白、非对象和未闭合 JSON。转为 Anthropic 同步 `input` 时校验 JSON 对象，无法表达的参数返回 `invalid_request`。缺省 IR 参数仍生成空对象。回归与任意 UTF-8 参数模糊测试见 `tool_arguments_test.go`。依据 [Chat tool arguments](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) 与 [Messages tool use](https://platform.claude.com/docs/en/agents-and-tools/tool-use/handle-tool-calls)。
- 已修复 Responses SSE 写出器丢失完成快照的问题。文本和拒答 part、工具参数与 reasoning item 均写入各自 `.done` 事件，`response.completed` 包含与完成事件一致的完整 `output`，所有事件按顺序带 `sequence_number`。多段思考增量使用稳定缓冲引用，避免复制 `strings.Builder`。回归和事件内容模糊测试见 `responses_stream_snapshot_test.go`。字段与顺序依据 [Responses streaming events](https://developers.openai.com/api/docs/guides/streaming-responses) 和 OpenAI Python SDK 官方生成类型。
- 已修复 Responses `response.output_item.done` 对缺失或非法 `item` 的静默忽略。该事件现在要求存在可解析的输出项，结构错误转为上游协议错误；合法消息快照仍由已到达的增量事件驱动正文输出。回归和任意事件负载模糊测试见 `responses_output_item_done_test.go`。依据 [Responses streaming events](https://developers.openai.com/api/docs/guides/streaming-responses) 与 Codex 的 [Responses SSE parser](https://github.com/openai/codex/blob/main/codex-rs/codex-api/src/sse/responses.rs)。
- 已修复 Anthropic `redacted_thinking` 的无状态回放丢失。opaque `data` 在请求、同步响应及 SSE 起始块中原样保留，缺少必需字段时拒绝解析。OpenAI Chat 与 Responses 无法表达 Anthropic 签名或密文回放，跨协议同步和流式写出均明确报错。回归与任意 UTF-8 opaque 值模糊测试见 `redacted_thinking_test.go`。依据 [Extended thinking redacted blocks](https://platform.claude.com/docs/en/build-with-claude/extended-thinking#redacted-thinking-blocks)。
- 已修复 Anthropic 请求 `thinking`、`metadata` 和 `output_config` 被静默丢弃的问题。模块以 JSON 对象切片保留官方配置并在 Anthropic 目标回写，标量或数组输入返回 `invalid_request`。OpenAI Chat 与 Responses 对这些协议专属设置返回 unsupported capability。回归与字段值模糊测试见 `anthropic_options_test.go`。依据 [Messages API](https://platform.claude.com/docs/en/api/messages/create) 与 [Extended thinking](https://platform.claude.com/docs/en/build-with-claude/extended-thinking)。
- 已修复 Anthropic 自定义工具 `strict` 在解码和编码中丢失的问题。字段顺序不再影响解析，明确的 `true` 与 `false` 均往返保留，并映射至 Chat 与 Responses 的对应函数工具字段。回归与字段顺序模糊测试见 `anthropic_tool_strict_test.go`。依据 [Messages tool definition](https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools)。
- 已补齐 Anthropic 自定义工具 `cache_control`、`input_examples` 和 `eager_input_streaming` 的同协议保留。字段位于 `type` 之前或之后均可解析，cache breakpoint、示例输入和增量输入设置都按原始 JSON 值写回。OpenAI 工具定义无法承载这些 Anthropic 配置时返回能力错误。工具搜索的 `defer_loading` 与 `allowed_callers` 属于范围外设置，解码时返回能力错误。回归及字段顺序模糊测试见 `anthropic_tool_options_test.go`。依据 [Messages tool definition](https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools) 与 [Prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)。
- 已修复 Anthropic 消息内容块 `cache_control` 的静默丢弃。系统文本、普通内容块及工具结果的嵌套内容均在 Messages 内保留，带缓存边界的 system 会写为内容块数组以维持边界。Chat 和 Responses 目标无法承载 Anthropic cache breakpoint 时返回能力错误。同步响应也保留同协议 cache metadata。回归与任意文本/TTL 模糊测试见 `anthropic_block_cache_test.go`。依据 [Messages API](https://platform.claude.com/docs/en/api/messages/create) 与 [Prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)。
- 已修复 Anthropic 文本块 `citations` 在请求和同步响应中的静默丢弃。citation 数组按原始 JSON 保留，字段顺序不影响解析；仅允许出现在文本块上。Chat 和 Responses 不能承载该引用元数据时返回能力错误。回归及字段顺序模糊测试见 `anthropic_citations_test.go`。依据 [Messages API](https://platform.claude.com/docs/en/api/messages) 与 [Messages streaming citations](https://platform.claude.com/docs/en/api/messages-streaming)。
- 已修复 Anthropic SSE `citations_delta` 的静默丢弃。引用对象作为独立流事件保留并在 Messages SSE 中原样写回，Chat 和 Responses 流目标返回能力错误；引用增量只接受已声明的文本块。分片、往返与目标拒绝测试见 `anthropic_citations_test.go`。依据 [Messages streaming](https://platform.claude.com/docs/en/api/messages-streaming)。
- 已修复 Anthropic SSE 内容增量未校验所属块的问题。`text_delta` 与 `citations_delta` 只接受活动文本块，`thinking_delta` 与 `signature_delta` 只接受普通 thinking 块，`input_json_delta` 只接受活动 `tool_use` 块；redacted thinking 与已结束或未知索引均拒绝增量，防止错配的工具 JSON 进入客户端工具循环。回归覆盖所有已声明增量与块类型组合，并对 SSE 分片边界模糊测试。依据 [Messages streaming](https://platform.claude.com/docs/en/api/messages-streaming) 与官方 Anthropic Python SDK 的 `RawContentBlockDelta` / `RawContentBlockStartEvent` 联合类型。
- 已校验 Anthropic SSE 消息阶段与内容块顺序。Reader 要求唯一 `message_start`、从 0 连续递增的 block index、顺序关闭内容块、`message_delta` 后拒绝后续内容块事件，并拒绝没有 message delta 的停止事件。协议允许留在末尾的未关闭工具块通过 IR completion 标记传给 Anthropic Writer，避免补发 `content_block_stop`；未关闭的文本、thinking 和其他内容块会报协议错误。缺少 block index 或未知 delta 类型会报协议错误。回归与分片模糊测试覆盖工具输入在 `tool_use` 与 `max_tokens` 终止的场景。依据 [Messages streaming](https://platform.claude.com/docs/en/api/messages-streaming) 与 [Fine-grained tool streaming](https://platform.claude.com/docs/en/agents-and-tools/tool-use/fine-grained-tool-streaming)。
- 已补全三协议缓存写入用量映射。Chat 与 Responses 的 `cache_write_tokens` 计入非重叠 `CacheWriteTokens`，Anthropic 的 `cache_creation` 5 分钟/1 小时分桶和 Responses 的 30 分钟/12 小时分桶在同协议同步响应及 SSE 中保留，跨协议遇到非零且时长不等价的细分时返回能力错误。Anthropic `thinking_tokens` 也映射到既有推理用量字段。Responses 写回始终包含必需的缓存读写与 reasoning 分桶，零值也会显式写出。回归覆盖三协议同步、流式和细分拒绝，并加入用量分桶模糊往返。依据 OpenAI Python SDK 官方 `CompletionUsage` / `ResponseUsage` 与 Anthropic Python SDK 官方 `Usage`。
- 已校验 OpenAI Chat 与 Responses usage 的必需总量字段。Chat 要求 `prompt_tokens`、`completion_tokens`、`total_tokens` 且总量等于前两者之和，Responses 对 `input_tokens`、`output_tokens`、`total_tokens` 执行同一校验。同步响应与 SSE 使用同一规则，缺字段或总量不一致均返回上游协议错误。回归覆盖同步、流式、字段缺失和不一致值，并加入两种 usage 结构的模糊校验。依据 [Chat Completion usage](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) 与 [Responses usage](https://developers.openai.com/api/reference/resources/responses/objects/response)。
- 已保留 Anthropic Messages 顶层 `cache_control` 请求字段。原始 cache breakpoint 在 Messages 同协议转换中回放，Chat 与 Responses 无等价字段时返回能力错误；对象类型经过校验，`null` 按缺省处理。回归覆盖 TTL 原样往返、非法类型与跨协议拒绝，并加入字段模糊往返。依据 [Messages API](https://platform.claude.com/docs/en/api/messages) 与 [Prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)。
- 已校验 OpenAI Chat `finish_reason`。同步响应必须提供非空的已知结束原因，SSE 对未知字符串返回协议错误；保留 `stop`、`length`、`tool_calls`、`content_filter` 和兼容旧响应的 `function_call` 映射。回归与映射模糊测试覆盖同步和流式路径。依据 [Chat Completion](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) 与 OpenAI Python SDK `ChatCompletion` / `ChatCompletionChunk` 类型。
- 已修复 OpenAI SSE 错误载荷的层级解析。Chat 错误信封与 Responses `response.failed.response.error` 均映射出 message、type、param 和 code，流式网关可按目标协议输出结构化错误。回归覆盖两种上游事件形态，并加入错误字符串字段模糊往返。依据 [Responses failed event](https://developers.openai.com/api/reference/resources/responses/events/response-failed) 与 OpenAI Python SDK `ResponseError`。
- 已修复 OpenAI Responses 同步 `status: failed` 被当作成功响应的问题。`response.error` 的必需 `code` / `message` 与可选 `type` / `param` 映射到错误信封，缺少错误对象时生成可读的通用失败；网关返回上游错误、释放预扣额度并记录失败，三个成功响应编码器拒绝吞掉 IR 错误。回归覆盖跨协议下游、错误字段缺失与错误形状模糊测试。依据 [Responses object](https://developers.openai.com/api/reference/resources/responses/objects/response)、[Responses failed event](https://developers.openai.com/api/reference/resources/responses/events/response-failed) 与 OpenAI Python SDK `ResponseError`。
- 已校验 OpenAI Responses 同步 `status`。缺省和 `null` 按可选状态处理，`completed`、`incomplete`、`failed` 分别映射正常结束、长度结束和错误；`queued`、`in_progress`、`cancelled` 及未知值在无状态同步转换中返回协议错误。回归与 status 字符串模糊测试覆盖以上分支。官方 `ResponseStatus` 枚举依据 [Responses object](https://developers.openai.com/api/reference/resources/responses/objects/response) 与 OpenAI Python SDK `ResponseStatus`。
- 已保留 OpenAI Responses `incomplete_details.reason`。同步响应和 `response.incomplete` SSE 完成快照保留原对象，同协议回放未知扩展原因；`max_output_tokens` 映射为 Chat `length` 和 Messages `max_tokens`，`content_filter` 映射为 Chat `content_filter` 和 Messages `refusal`，`steered`、`max_messages`、`reasoning_deadline_exceeded` 等目标无法表达的原因明确返回能力错误。回归与原因字符串模糊测试见 `responses_incomplete_details_test.go`。依据 [Responses object](https://developers.openai.com/api/reference/resources/responses/objects/response) 与 OpenAI Python SDK `IncompleteDetails`。
- 已保留 OpenAI Responses `response.error.misalignment`。结构化原始 JSON 在同步失败响应、`response.failed` SSE 和 OpenAI Chat / Responses 错误目标中回放；Anthropic Messages 没有等价字段，错误编码返回能力错误，网关降级为带 `unsupported_capability` 的明确错误信封。回归与字段字符串模糊测试见 `responses_misalignment_test.go`。字段结构依据 OpenAI Python SDK `ResponseError` / `Misalignment`。
- 已补齐 Anthropic 错误信封。`error.details` 原始对象、其中的 `error_code`、顶层 `request_id` 和未知 `error.type` 均进入 IR，Messages 同协议同步/SSE 回放保持原值；OpenAI 目标没有等价的 details 和 request ID 时返回能力错误。回归与字段模糊测试见 `anthropic_error_shape_test.go`。依据 Anthropic Python SDK `APIStatusError` 与 `ErrorDetails`。
- 已阻止没有结构化错误信封的同步 `FinishError` 被编码成正常完成。Chat、Responses 和 Messages 成功响应编码器均返回协议错误；包含原始 Anthropic stop reason 的同协议响应仍按原生字段回放，跨协议不可表达原因继续返回能力错误。回归见 `responses_failed_test.go` 与 `anthropic_stop_reason_test.go`。
- 已阻止没有结构化错误事件的 SSE `EventResponseCompleted(FinishError)` 被三种成功流编码器写成正常终止。流错误必须使用 `EventError`，带原始 Anthropic stop reason 的 Messages 终止仍保留原值，向 OpenAI 目标投影时继续校验可表达能力。Anthropic `refusal` 仍作为带 `stop_reason: refusal` 的正常消息终止处理。回归见 `stream_finish_error_test.go`。依据 [Chat Completions streaming events](https://developers.openai.com/api/reference/resources/chat/subresources/completions/streaming-events)、[Responses streaming events](https://developers.openai.com/api/reference/resources/responses/streaming-events)、[Anthropic streaming messages](https://platform.claude.com/docs/en/build-with-claude/streaming) 与 [Anthropic streaming refusals](https://platform.claude.com/docs/en/test-and-evaluate/strengthen-guardrails/handle-streaming-refusals)。
- 已修复 Anthropic `stop_reason`、`stop_sequence` 和 `stop_details` 被折叠或丢弃的问题。Messages 同步响应和 SSE 保留原始终止元数据；OpenAI 可表达的自然结束、输出长度、客户端工具调用和拒答原因映射到对应 finish reason。服务端工具暂停、超时恢复、上下文窗口耗尽、compaction、schema enforcement 失败及未知原因返回能力错误。stop sequence/detail 无 OpenAI 等价字段时同样拒绝转换，并校验 reason 与 sequence 一致。回归与字段顺序模糊测试见 `anthropic_stop_reason_test.go`。依据 [Messages API](https://platform.claude.com/docs/en/api/messages)、[Anthropic stop reasons](https://platform.claude.com/docs/en/build-with-claude/handling-stop-reasons) 与 OpenAI [Chat finish reason](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) / [Responses incomplete details](https://developers.openai.com/api/reference/resources/responses/objects/response)。
- 已修复 OpenAI Responses 输出文本 `annotations` 在同步响应、assistant 历史输入与 SSE annotation-added 事件中的静默丢弃。URL、file、container-file 和 file-path annotation 对象数组在 Responses 内保留，Chat 与 Messages 目标无法表达时返回能力错误。annotation 事件按 content part 索引关联并进入最终 `response.content_part.done`、`response.output_item.done` 和 response 快照。回归、字段顺序和 SSE 分片模糊测试见 `responses_annotations_test.go`。依据 [Responses output text](https://developers.openai.com/api/reference/resources/responses/objects/response_output_text) 与 [Responses streaming](https://developers.openai.com/api/docs/guides/streaming-responses)。
- 已将请求范围限定为无状态。三协议解码与编码统一拒绝 `previous_response_id`、`store:true`、`background:true`，显式 false 可通过；Responses 写出始终发送 `store:false`，覆盖官方默认存储行为。默认 capability 集移除状态续接选项。回归与布尔/ID 模糊测试见 `stateless_scope_test.go`。依据 [Responses create parameters](https://developers.openai.com/api/reference/resources/responses/methods/create)。
- 已修复 OpenAI Responses 请求选项被拒绝或静默丢弃的问题。`include`、`reasoning`、`text` 以及 Codex 常用服务等级、提示缓存、客户端元数据和流选项等均在 Responses 内原样往返；跨协议没有已验证的等价表示时返回能力错误。回归覆盖字段类型、字段顺序、完整 JSON 值和模糊往返，见 `openai_responses_options_test.go`。其中 `reasoning.encrypted_content` 是官方说明的无状态 reasoning 回放字段。依据 [Responses create parameters](https://developers.openai.com/api/reference/resources/responses/methods/create)、[Responses reasoning guide](https://developers.openai.com/api/docs/guides/reasoning) 与 [Codex Responses 请求类型](https://github.com/openai/codex/blob/main/codex-rs/codex-api/src/common.rs)。
- 已补齐 Codex 无状态 Responses 工具循环的 assistant message `phase`。`commentary` 和 `final_answer` 在请求历史、同步响应、SSE `response.output_item.added` 及后续回放中保留，多个 phase 会保持为有序输出项；并行 `function_call`、客户端 `function_call_output`、`call_id` 和 reasoning `encrypted_content` 同时覆盖。Chat 与 Messages 没有等价 phase 字段时返回能力错误。回归和 phase 字符串模糊测试见 `codex_tool_loop_test.go`。依据 OpenAI Python SDK `ResponseOutputMessage.phase`、`ResponseFunctionToolCall` 和 `stateless_responses.py` 示例。
- 已补齐 Claude Code 无状态 Messages 工具循环的必需字段和签名回放。`tool_use` 必须带非空 `id`、`name`、对象 `input`，客户端 `tool_result` 必须带非空 `tool_use_id`，普通 `thinking` 必须带官方返回的非空 `signature`；多个并行工具结果、后续 assistant 回合和同协议同步回放保持顺序，缺字段直接返回请求错误。`redacted_thinking` 仍按其 opaque `data` 规则回放。回归与签名模糊测试见 `claude_tool_loop_test.go`。依据 Anthropic Python SDK `ToolUseBlockParam`、`ToolResultBlockParam`、`ThinkingBlockParam`，其中 SDK 明确要求 thinking block 原样、按原顺序回传。
- 已补齐三协议错误信封的 3×3 投影测试。OpenAI Chat / Responses 的 `type`、`message`、`param`、`code` 与 `misalignment` 在两个 OpenAI 目标间保留，Anthropic Messages 的 `error.details`、`error_code`、未知 `error.type` 和 `request_id` 在 Messages 目标保留；OpenAI 的 `param` / 非等价 `code`、Responses `misalignment` 以及 Anthropic details / request ID 跨目标统一返回能力错误。网关遇到目标错误格式无法直接承载时，会生成目标协议可表达的 `unsupported_capability` fallback，不再以状态码 0 写出。回归和字段模糊测试见 `error_projection_matrix_test.go`。
- 已收紧无状态范围。四类服务端托管工具 `web_search`、`file_search`、`computer_use` 和 `code_interpreter` 不再通过模型能力 JSON opt-in，三协议请求解码、编码和能力校验统一返回 unsupported capability；客户端执行的 function tool loop 仍按请求历史中的 tool call / tool result 回放。回归见 `hosted_tool_scope_test.go`。
- 已完成同步响应契约复核。三协议的正常结束、长度结束、内容过滤和客户端工具调用在 3×3 目标矩阵中保持终止原因与 usage，Responses `completed` / `incomplete` / `failed` 状态及 `incomplete_details` 继续按对象语义校验，无法表达的终止详情沿用能力错误。回归和终止原因模糊测试见 `sync_contract_test.go`，协议专属状态与用量字段见 `responses_failed_test.go`、`responses_incomplete_details_test.go`、`usage_details_test.go`。
- 已完成 SSE 契约复核。三协议的事件顺序、内容块和工具索引、思考回放、累计 usage、结构化错误事件以及显式终态均经过 3×3 转换和重新解码验证；缺失终态、终态后事件、Chat `[DONE]`、Responses completed/incomplete/failed 和 Messages `message_stop` 的规则保持一致。回归与分片模糊测试见 `matrix_test.go`、`stream_terminal_test.go`、`responses_stream_snapshot_test.go`、`anthropic_stream_lifecycle_test.go` 和各协议错误测试。
- 已重新运行同步与 SSE 3×3 矩阵及网关错误结算回归。同步使用 `TestMatrixAll9RequestAndSyncResponseCombinations`，流式使用 `TestMatrixAll9StreamingCombinationsAndAssembler`，网关覆盖上游 SSE error、Responses failed、客户端断连部分结算和空断连释放，结果全部通过。
- 已逐一运行协议包全部 32 个 `Fuzz*` target，每个 target 使用独立的 `go test -fuzz=... -fuzztime=3s -parallel=1`。非法 UTF-8 输入暴露的错误消息、thinking signature、Responses phase 归一化问题已修正，失败语料保存在 `backend/internal/protocol/testdata/fuzz/` 并作为后续回归输入。测试在 WSL Ubuntu 24.04 的原生 ext4 路径 `/root/HyperLLM/backend` 中全部通过。
- 已完成最终静态与全量验证。Windows 环境中的 `go test ./...`、`go vet ./...` 和 `golangci-lint run` 全部通过，lint 报告 `0 issues`。WSL Ubuntu 24.04 中的 `go test ./...`、`go vet ./...`、依赖边界检查和 `CGO_ENABLED=1 go test -race ./...` 全部通过。`gofmt -l .` 仅报告既有的 `backend/internal/protocol/sse.go`，本轮改动文件均已格式化。

- 已修复 Responses reasoning item 的 `content` 在 `type` 之前时的解析。通过游标保留原始切片，在取得判别字段后解析，覆盖请求历史、同步响应和 `response.output_item.done`。显式空 `content: []` 保留数组，缺省或 `null` 保留缺省语义。回归与字段顺序模糊测试见 `responses_order_test.go`。字段结构依据 [Responses reasoning item](https://developers.openai.com/api/reference/resources/responses/objects/response/#output-reasoning-content)，对象无序语义依据 [RFC 8259 §4](https://www.rfc-editor.org/rfc/rfc8259#section-4)。
- 已修复 SSE 提前 EOF 被接受或补成正常完成的问题。Chat 需要 `finish_reason` 和 `[DONE]`，Responses 需要 `response.completed`、`response.incomplete`、`response.failed` 或 `error`，Messages 需要 `message_stop` 或 `error`。Chat usage 帧到达后继续等待 `[DONE]`，终止后的 JSON 事件返回上游协议错误。覆盖三个 Reader 的截断位置与分片边界模糊测试见 `stream_terminal_test.go`。依据 [Chat stream options](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create/#body-stream_options)、[Responses streaming](https://developers.openai.com/api/docs/guides/streaming-responses) 与 [Messages streaming](https://platform.claude.com/docs/en/build-with-claude/streaming)。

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
