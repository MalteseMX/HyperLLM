# IR 协议转换的语义与顺序约束

本文面向协议适配器和 IR，说明下游请求经过 IR 转换为上游请求时的
正确性要求。主要涉及 `backend/protocol` 中的 `readRequest`、IR 类型和
`writeRequest`，响应及流式转换也需要遵守对应协议的顺序约束。

## 1. 正确性目标

**协议转换必须同时保持字段语义、消息与内容块的先后顺序、分组边界和关联关系，
并满足目标协议的约束。字段完整性与顺序正确性需要分别验证。**

一个请求包含参数和有序的会话历史。即使所有字段值都已写入目标请求，移动一段
文本、拆开一组工具结果、合并不同角色的指令，也可能改变模型接收到的上下文，
或使上游拒绝请求。

对于下游接受的每个请求字段，都需要明确其在 IR 中的表示、目标协议的映射方式，
以及不支持时的处理方式。无法保持语义的转换应明确拒绝，或遵循已经文档化的
降级策略，不能静默丢弃字段或重排历史来凑出一个请求。

JSON 标准将对象定义为无序的键值集合，将数组定义为有序序列 [1]。
`messages`、`content`、`input` 等数组中元素的位置，以及工具调用与结果之间的
依赖关系，都属于这里需要检查的顺序。对象键的序列化位置通常不承担这些语义。

## 2. 需要保持的信息

| 维度 | 开发时需要检查的内容 | 典型错误 |
|---|---|---|
| 字段语义 | 值、类型、默认值，以及缺省与显式设置的区别 | 丢失工具选择、状态字段或采样参数 |
| 消息顺序 | 用户、助手、工具结果及指令在历史中的位置 | 把工具结果后的用户正文移到结果前面 |
| 内容块顺序 | 文本、thinking、工具调用等内容的相对位置 | 按类型分类后统一先输出文本 |
| 分组边界 | 一条消息或一个 item 包含哪些内容，何时允许拆分与合并 | 将一组并行工具结果拆成目标协议不接受的结构 |
| 关联关系 | 调用 ID、结果 ID，以及目标协议要求的相邻关系 | 仅按列表位置配对结果，或在调用和结果之间插入正文 |
| 回放信息 | 角色、item ID、签名、加密内容及其协议来源 | 丢失 reasoning ID，或把其他协议的加密内容作为签名发送 |

转换可以按目标协议要求改变表示形式，包括一对多拆分和多对一合并。
每一次拆分、合并或字段提升都需要说明如何保持上述信息，不能默认一个 IR
消息总是对应一个目标协议消息。

## 3. Reader、IR 与 writer 的职责

### Reader 保留源协议中的语义

`readRequest` 需要保留源消息和内容块的顺序，以及后续写出所需的边界和元数据。
将混合内容拆成多个 IR 消息时，也要保留它们的先后关系。

如果 reader 已经改变顺序或丢失边界，writer 可能无法恢复原始含义。
因此，输出端发现顺序问题时，也要追查信息是否在进入 IR 时已经丢失。

### IR 保留目标转换所需的信息

IR 的有序列表需要承载有序语义。新增内容类型或归一化逻辑时，应检查信息是否
足够支持写出及后续历史回放，包括消息角色、内容顺序、调用关联和必要的来源信息。

签名与加密内容具有协议语义。不能仅因两者都能存入字符串，就把不同协议的
回放数据视为可互换。需要原样回传的信息应保留原始结构和必要的标识。

### Writer 满足目标协议的结构和顺序约束

`writeRequest` 需要结合完整消息序列组织目标请求，检查跨消息的关联和分组。
仅逐个转换字段、内容块或消息，无法覆盖全部约束。

- 按原始顺序遍历内容。需要将连续文本合为一个目标 message 时，遇到独立的
  reasoning 或工具调用 item 就结束当前文本段，再按当前位置输出对应 item。
- 按目标协议要求拆分或合并工具结果，保留调用 ID 和结果之间的对应关系。
- 提升指令到顶层字段前，确认角色、作用范围、消息边界和历史位置的语义仍成立。
  多条指令直接拼接成字符串需要单独验证。
- 目标协议无法表达的结构，应走明确的不支持处理，不能通过静默重排掩盖问题。
- 顺序规则以目标协议、所用功能和相关模型的官方文档为准。不能为所有协议套用
  一种固定的内容类型排序，也不能从单个示例推导出协议没有规定的限制。

## 4. 必须覆盖的转换场景

以下示意只展示顺序和分组，省略完整请求中的其他字段。

### Anthropic 工具结果与用户正文

对于普通客户端工具调用，Anthropic 要求工具结果紧接对应的助手工具调用消息，
同一条用户消息中的全部 `tool_result` 排在正文之前 [2]。

```text
assistant [tool_use(A)]
user      [tool_result(A), text("继续")]
```

经过 IR 拆分和重新写出后，需要保持这两个内容块的相对顺序。
如果拆成 `USER(text)` 和 `TOOL(result)` 并按此顺序输出，就会使正文跑到工具
结果前面。服务端工具混用等功能有额外约束，应分别查阅对应文档。

### 并行工具结果的分组与拆分

Anthropic 普通客户端并行工具调用要求在下一条用户消息中一起返回各调用的结果，
并通过 `tool_use_id` 关联 [3]。Chat Completions 的官方示例则为每个工具调用
分别追加一条带 `tool_call_id` 的 `tool` 消息 [4]。

```text
IR
  TOOL [result(A), result(B)]

Chat Completions
  tool(call_id=A, result=A)
  tool(call_id=B, result=B)

Anthropic Messages
  user [tool_result(A), tool_result(B)]
```

Chat writer 需要支持从一个 IR 消息展开多个目标消息。
Anthropic writer 需要按同一轮调用组织工具结果。配对依据是调用 ID，具体的
相邻关系和分组规则由目标协议决定。

### Responses reasoning 与工具调用回放

OpenAI 要求手动维护 Responses 历史时，保留原始 input 和各次响应 output item
的顺序，再追加新 item。工具调用续接时，也需要带回相关 reasoning item [5]。

```text
reasoning → function_call → function_call_output → 后续内容
```

writer 在拆分 assistant 内容时，不能把所有文本提前输出，再补上 reasoning
和 function call。没有可读摘要也不能作为丢弃加密 reasoning 的依据。
回放所需的标识、摘要结构和加密内容需要一并保留。

Claude 的 thinking 在工具调用续接时也需要完整、原样回传 [6]。
协议间转换这类内容时，需要明确目标支持范围和来源兼容性。

## 5. 验证要求

字段覆盖与序列约束应各有断言。测试需要直接检查最终写出的 JSON 结构和数组
顺序，包括消息数量、角色、内容分组、调用 ID 和回放元数据。

| 场景 | 需要验证的内容 |
|---|---|
| 字段映射 | 已接受字段在目标中的值、默认值和不支持处理 |
| 混合 assistant 内容 | thinking、文本和工具调用转换后的相对顺序 |
| 工具结果附带正文 | 结果与正文的顺序，以及目标消息分组 |
| 多个工具调用 | 每个结果按 ID 关联，目标要求的拆分或合并正确 |
| 多轮工具续接 | 各轮调用、结果和后续消息的边界保持正确 |
| 多条指令 | 角色、作用范围、顺序和文本边界保持正确 |
| reasoning 回放 | 空摘要但有加密内容、多个摘要片段和所需标识得到保留 |
| 无法表达的输入 | 返回明确的不支持结果，或符合已有的降级策略 |

自己的 writer 输出再交给自己的 reader 读回，可以作为补充测试。
两个适配过程可能接受相同的错误结构，因此还需要依据官方协议和 fixture，
直接断言目标请求。上游接受请求也只验证了接受性，语义是否保留仍需单独检查。

## 6. 修复状态

以下状态更新于 2026-10-23。

| 缺陷 | 状态 |
|---|---|
| Anthropic 工具结果与正文分组 | 已修复。IR 保留完整混合用户消息，并统一定义工具结果片段的分组操作 |
| Chat 多工具结果展开 | 已修复。IR 提供无损拆分操作，Chat 和 Responses 均按结果顺序展开，正文保留在最后 |
| thinking 回放信息和来源混用 | 已修复。IR 区分 Claude 签名与 Responses reasoning 回放结构，保留空摘要加密项及流式最终数据 |
| Responses 指令角色与边界丢失 | 已修复。IR 独立保存请求级 instructions，历史 system/developer 消息保留角色、边界与位置 |
| Responses 混合 assistant 内容重排 | 已修复。按 IR 顺序写出连续文本段和独立 item，同步与流式路径采用相同的相对顺序 |

### IR 消息和工具回复

`IrMessage.content` 是不可重排的有序内容。一条 `USER` 消息可以包含工具结果
前缀和随后的正文，两者必须保存在同一条 IR 消息中。构造器拒绝正文后的结果、
其他角色中的结果，以及空的或包含普通正文的 `TOOL` 消息。

`TOOL` 表示独立工具角色协议产生的结果片段。`IrConversation.groupToolTurns`
将连续 assistant 片段组成一次助手轮次，将连续结果片段和紧随其后的普通用户消息
组成一次工具回复，保留结果 ID 和块顺序，
不跨越 assistant 边界，也不合并已有混合用户消息的边界。Anthropic writer
使用这一操作适配单条用户消息的结构，reader 保留原始混合消息。

`IrMessage.splitToolResults` 提供相反方向的投影，一条混合用户消息或多结果
`TOOL` 消息被拆成按 ID 关联的独立结果和可选的后续用户正文，原 IR 不变。
Chat writer 为每个结果生成独立 `tool` 消息，Responses writer 为每个结果
生成独立 `function_call_output`。适配器不再自行推断结果与正文的顺序。

### Thinking 回放数据

`ThinkingBlock` 的 `replay` 使用 `IrThinkingReplay` 区分来源。Anthropic 变体只保存
Claude 签名，Responses 变体保存原始 reasoning ID、有序 summary、可选 content、
encrypted_content 和 status。无摘要但有加密内容的 item 仍保留为一个块。
Responses 可读文本由结构化字段派生，构造器拒绝文本与回放数据不一致。

IR JSON 写出 typed replay。读取旧版顶层 signature 时只按 Claude 签名解释，
同时提供 signature 和 replay 会被拒绝。encrypted_content 的 null 与缺省归一为缺省。
Responses 请求回放必须提供本协议数据，缺少元数据或跨协议不透明数据会明确报错。
新生成的无来源 thinking 可用于响应输出，不能据此伪造可回放的请求项。

流式 `ContentBlockStart` 可携带来源和初始回放数据，`ThinkingBlockCompleted`
携带完整块并替换初始数据。Responses reader 从 `response.output_item.done`
取得最终加密数据，writer 保留 ID，并在完成事件及最终 output 中写出完整结构。
原生 Responses thinking 缺少最终数据时拒绝完成，避免回放中途的加密片段。
Claude 的签名增量继续通过 `ThinkingSignatureDelta` 传递，不转换为 Responses
加密字段。两种协议的 writer 均拒绝外来来源的回放数据。

### 请求级指令与历史指令

`IrRequest.instructions` 保存 Responses 顶层指令，与 `messages` 中的历史消息分开。
顶层指令和 `previous_response_id` 同时出现时，只作用于本次请求，不能作为历史中的
永久 system 消息保存。缺省或 null 表示没有请求级指令，空字符串仍作为显式值保留。

Responses writer 只从这一字段生成顶层 instructions。历史中的 SYSTEM、DEVELOPER
保持各自角色、内容块边界和消息位置，直接写入 input，直接保留所有内容和位置。usage 估算包含请求级指令文本。

对无状态目标，IR 的 `messagesWithInstructions` 提供一个显式投影，在历史前添加
一条 SYSTEM 指令，原始历史不变。Chat 使用这条消息，Anthropic 将其作为独立的
system 文本块。该投影不能表达有 previous_response_id 的继承规则，因此拒绝这种
续接，Chat 和 Anthropic writer 继续拒绝所有不支持的 state 字段。

### Assistant 内容的有序投影

`IrMessage.content` 和 `IrResponse.content` 按有序内容解释。Responses writer 只将
相邻的文本与 refusal 放入同一个 message，遇到 thinking 或工具调用时先结束当前
文本段，再输出独立 item，之后重新开始文本段。不同 IR 消息保留各自边界。
同步请求和响应共用这一投影，空文本块也保留，生成的多个 message 使用独立 ID。

流式路径按照块开始顺序分配 output_index，相邻文本与 refusal 共用 message，
遇到独立 item 或新的 MessageStart 后开启新 message。每个块独立累计文本，
增量、item 完成事件与最终 output 使用同一组 ID 和索引。响应级 SSE 事件保留
标准 type 和 response 包装，回归测试覆盖完整的生成事件序列及最终数组。

## 7. 官方参考

下列资料于 2026-10-23 核对。实现新增功能时，应继续核对相应协议与模型的约束。

1. RFC 8259，第 1 节定义 JSON 对象和数组的语义。
   `https://www.rfc-editor.org/rfc/rfc8259`
2. Anthropic，Handle tool calls，包含客户端工具结果的格式与顺序要求。
   `https://platform.claude.com/docs/en/agents-and-tools/tool-use/handle-tool-calls`
3. Anthropic，Parallel tool use，尤其是 Execution semantics。
   `https://platform.claude.com/docs/en/agents-and-tools/tool-use/parallel-tool-use`
4. OpenAI，Function calling，包含 Chat Completions 工具结果的追加方式。
   `https://developers.openai.com/api/docs/guides/function-calling`
5. OpenAI，Reasoning models，尤其是 Keeping reasoning items in context。
   `https://developers.openai.com/api/docs/guides/reasoning`
6. Anthropic，Thinking，尤其是 Preserving thinking blocks。
   `https://platform.claude.com/docs/en/build-with-claude/thinking`

7. OpenAI 官方 SDK，Responses reasoning item 的请求结构与流式回放说明。
   `https://raw.githubusercontent.com/openai/openai-python/main/src/openai/types/responses/response_reasoning_item_param.py`
8. OpenAI 官方 SDK，Responses instructions 的请求作用范围和续接规则。
   `https://raw.githubusercontent.com/openai/openai-python/main/src/openai/types/responses/response_create_params.py`
