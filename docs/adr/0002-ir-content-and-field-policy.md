# 0002. IR 内容块与严格字段策略

- Status: Accepted
- Date: 2026-10-12

## Context

三种协议的 message content 结构不同：Anthropic 以 content block 数组为主，OpenAI Chat 以字符串或 part 数组为主，OpenAI Responses 以 item 数组为主。网关需要在不丢失语义的前提下统一表达文本、图片、文件、工具调用、工具结果、思考内容和拒答。

客户端或上游可能携带网关不认识的字段。如果静默丢弃或原样透传，会绕过能力检查并造成难以定位的行为差异。

## Decision

1. IR v1 的 message content 是有序的 typed block 列表，支持：
   - `text`
   - `image`
   - `file`
   - `tool_call`
   - `tool_result`
   - `thinking`
   - `refusal`
2. block 顺序必须保留；有协议关联语义的 block 使用稳定 `id`，没有关联语义的 block 不强制生成 ID。
3. 每个 block 只允许 `ir-v1` 声明的字段。任意层级出现未知字段默认返回 `invalid_request`，不做静默忽略。
4. 已知但目标协议或上游不支持的内容块或字段，由能力注册表判定后拒绝；adapter 不得降级成文本或丢弃。
5. vendor extension 只能放在显式命名的扩展容器中，并且必须同时满足：
   - 使用命名空间键；
   - 在能力注册表中对目标协议启用；
   - 有对应的 reader/writer 映射。
   不满足任一条即拒绝。
6. 消息角色由 `ir-v1` 定义；adapter 必须显式映射协议角色。无法无损映射的角色组合必须拒绝，不允许静默合并。
7. 空内容、空 block 列表、缺失必填字段按 IR 校验规则拒绝；不使用 `null` 表示“未提供”。

## Consequences

- adapter 需要完整的正向和反向字段校验，代码量增加。
- 负向测试（未知字段、未知 block、未启用扩展、角色无法映射）是必需项。
- 新增内容块或字段必须同时更新 IR 版本、能力注册表和至少一个 adapter；否则网关会按未知能力拒绝。
- 客户端使用非标准字段时会收到明确错误，而不是“看似成功但行为变化”。

## Alternatives

- **宽松解析，忽略未知字段**：会隐藏上游或客户端差异，拒绝。
- **把 content 当作不透明 JSON 透传**：无法统一校验、流事件和跨协议映射，拒绝。
- **只支持 text，其他内容按字符串拼接**：丢失图片、工具调用和 thinking 语义，拒绝。
- **所有扩展默认放行**：绕过能力检查，拒绝。

## References

- `docs/backend-todo.md` B 部分
- `docs/adr/0001-canonical-ir.md`
