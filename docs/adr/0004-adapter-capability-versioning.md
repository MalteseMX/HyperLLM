# 0004. Protocol adapter 边界、能力注册表与 IR 版本

- Status: Accepted
- Date: 2026-10-12

## Context

网关需要支持三种协议的双向转换，并允许上下游协议不同。不同协议对内容块、工具、usage、流式、状态字段和托管工具的支持范围不同。

如果把协议差异散落在路由或 adapter 内部，会出现隐式降级、错误延迟暴露和难以统一观测的问题。

## Decision

1. adapter 分为 reader 和 writer：
   - reader：协议 wire 数据 → IR；
   - writer：IR → 协议 wire 数据。
2. adapter 只做编解码和字段映射；不负责鉴权、路由、限流、重试、熔断、连接池或上游 HTTP 调用。
3. 每个请求的 adapter 不持有跨请求可变状态；流式映射状态只存在于当前流的生命周期内。
4. 能力注册表按“协议 × 能力”声明支持范围，至少覆盖：
   - 内容块类型；
   - 工具定义、工具选择、并行工具调用；
   - 流式事件；
   - usage；
   - 状态字段；
   - 托管工具。
   上游模型能力由控制面配置提供，网关在请求上游之前完成能力过滤。
5. 目标协议或上游不支持某个已知能力时，返回明确错误并列出缺失能力；adapter 不得静默丢弃、降级或改写语义。
6. OpenAI Responses 的有状态字段和托管工具先按能力开关处理：
   - `previous_response_id`、`store`、`background`；
   - web search、file search、computer use、code interpreter。
   未启用的能力直接拒绝，不在本期实现状态存储或托管工具执行。
7. IR 版本为 `ir-v1`。adapter 声明自己支持的 IR 版本；网关拒绝版本不匹配的组合。
8. `ir-v1` 的兼容演进规则：
   - 新增可选字段必须同时进入 IR 定义和能力注册表；
   - 不改变已有字段语义；
   - 破坏性变更使用 `ir-v2`，并保留一段双读或双写窗口。
9. ID 与 model 回写：
   - adapter 保留上游提供的 message、response、item ID；
   - 上游缺失且协议要求时，由网关生成稳定 ID；
   - 下游响应中的 `model` 写回下游模型别名，不回写上游 provider 的内部模型名。

## Consequences

- 新增协议或能力时，需要同时更新 IR、能力注册表、adapter 和矩阵测试。
- 上层业务逻辑不感知具体协议，只依赖 IR 和能力检查结果。
- 不支持的组合会在请求上游前失败，避免把错误留到流式响应中途。
- 本期不实现 Responses 状态存储和托管工具执行，只做能力门控。

## Alternatives

- **协议两两转换**：组合爆炸，拒绝。
- **adapter 内部做路由或重试**：职责重复且难以统一观测，拒绝。
- **不支持的能力静默降级为文本**：会产生错误结果且难以发现，拒绝。
- **不引入能力注册表，靠 adapter 运行时判断**：无法在路由前过滤，拒绝。

## References

- `docs/backend-todo.md` B 部分
- `docs/adr/0001-canonical-ir.md`
- `docs/adr/0002-ir-content-and-field-policy.md`
- `docs/adr/0003-ir-streaming-and-sse.md`
