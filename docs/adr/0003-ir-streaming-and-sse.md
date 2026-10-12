# 0003. IR 流事件与 SSE codec 边界

- Status: Accepted
- Date: 2026-10-12

## Context

三种协议的流式响应使用不同的 envelope 和结束标记：OpenAI Chat 使用 `data: [DONE]`，Anthropic Messages 使用 `message_stop`，OpenAI Responses 使用 `response.completed`。

SSE 本身还存在多行 `data:`、注释或心跳帧、CRLF、UTF-8 多字节字符跨 TCP 包等问题。如果每个 adapter 各自解析 SSE，会重复实现且容易在边界条件上不一致。

## Decision

1. IR 流是一组有序的 typed event，至少包含：
   - `response_start`
   - `message_start`
   - `content_block_start`
   - `content_block_delta`
   - `content_block_stop`
   - `tool_input_delta`
   - `usage`
   - `response_completed`
   - `error`
2. `response_completed` 和 `error` 是终止事件；一个流只能有一个终止事件，终止事件之后不得再产生任何 IR 事件。
3. `usage` 最多出现一次，必须在终止事件之前；上游没有 usage 时，网关估算后以 `source=estimated` 发出。
4. SSE codec 只负责传输层分帧：
   - 解析 `event:`、`data:`、空行分隔和多行 data；
   - 识别并忽略注释或心跳帧；
   - 增量解码 UTF-8，正确处理多字节字符跨包；
   - 把 `[DONE]` 作为协议标记交给对应 reader，不在 codec 内解释为 IR 事件。
5. 协议结束标记到 IR 终止事件的映射由 reader 负责：
   - Chat `[DONE]` → `response_completed`
   - Anthropic `message_stop` → `response_completed`
   - Responses `response.completed` → `response_completed`
   - 协议错误事件 → `error`
6. 心跳或 keepalive 是传输层行为，不进入 IR 事件流。
7. 下游取消必须取消上游请求；流式写出不得无界缓冲，慢客户端按网关的超时和背压策略断开。

## Consequences

- SSE codec 可被三个 reader 复用，边界条件只需要测试一次。
- adapter 负责“协议事件 → IR 事件”和“IR 事件 → 协议事件”的映射，不重复实现 SSE 分帧。
- 必须覆盖 UTF-8 跨包、CRLF、多行 data、注释帧、终止事件顺序等测试。
- 终止事件后出现数据视为协议错误；不能静默追加。

## Alternatives

- **每个 adapter 自带 SSE 解析**：重复实现且容易出现不一致，拒绝。
- **先聚合完整响应再解析**：破坏流式语义和 TTFT，拒绝。
- **把心跳或注释当作 IR 事件**：污染事件流，拒绝。
- **在 codec 内直接映射 `[DONE]` 为完成事件**：codec 会耦合具体协议，拒绝。

## References

- `docs/backend-todo.md` B 部分
- `docs/adr/0001-canonical-ir.md`
