# Architecture Decision Records

本目录记录已接受的架构决策。ADR 只记录决策与后果，不维护实现进度；实现状态以代码为准。

## 状态

- `Proposed`
- `Accepted`
- `Superseded`
- `Deprecated`

## 索引

| 编号 | 标题 | 状态 | 日期 |
|---|---|---|---|
| [0001](0001-canonical-ir.md) | 所有协议统一走 Canonical IR | Accepted | 2026-10-12 |
| [0002](0002-ir-content-and-field-policy.md) | IR 内容块与严格字段策略 | Accepted | 2026-10-12 |
| [0003](0003-ir-streaming-and-sse.md) | IR 流事件与 SSE codec 边界 | Accepted | 2026-10-12 |
| [0004](0004-adapter-capability-versioning.md) | Protocol adapter 边界、能力注册表与 IR 版本 | Accepted | 2026-10-12 |
| [0005](0005-tenancy-id-and-migrations.md) | 租户边界、ID 与迁移归属 | Accepted | 2026-10-14 |
| [0006](0006-prepaid-wallet-holds-ledger.md) | 预付费钱包、Redis 预占与单一账本表 | Accepted | 2026-10-14 |
| [0007](0007-redis-keys-lua-rate-limits.md) | Redis key、Lua 原子操作与限流 | Accepted | 2026-10-14 |
| [0008](0008-kafka-topics-event-schema.md) | Kafka topic、事件 envelope 与版本兼容 | Accepted | 2026-10-14 |
| [0009](0009-ledger-debezium-boundary.md) | 单一账本表与 Debezium 边界 | Accepted | 2026-10-14 |
| [0010](0010-config-snapshot-atomic-switch.md) | 配置快照、版本与原子切换 | Superseded | 2026-10-14 |
| [0011](0011-single-ledger-table-indexes.md) | 早期单一账本表与索引 | Accepted | 2026-10-14 |
| [0012](0012-redis-aof-recovery-hold-rebuild.md) | Redis AOF、恢复与 hold 处理 | Accepted | 2026-10-14 |
| [0013](0013-domain-model-and-jooq-persistence.md) | Domain 模型与 jOOQ 持久化边界 | Accepted | 2026-10-14 |
| [0014](0014-gateway-runtime-startup-snapshot.md) | Gateway v1 运行时、启动快照与交付切片 | Accepted | 2026-10-14 |

## 模板

```markdown
# NNNN. 标题

- Status: Accepted
- Date: YYYY-MM-DD

## Context

为什么需要这个决策。

## Decision

决定了什么。

## Consequences

带来的约束、成本和后续影响。

## Alternatives

考虑过但未采用的方案及原因。

## References

相关文档和 ADR。
```

## 约定

- 文件名使用 `NNNN-kebab-case.md`。
- 编号递增，不复用。
- 决策变更时新增 ADR，并把旧 ADR 标记为 `Superseded`。
- 日期使用 `YYYY-MM-DD`。
- ADR 不复制完整协议字段表；字段定义以 IR 模型和代码为准。
