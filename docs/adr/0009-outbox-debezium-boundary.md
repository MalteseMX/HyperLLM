# 0009. Outbox + Debezium 边界

- Status: Accepted
- Date: 2026-10-12

## Context

控制面修改（Provider、ModelGroup、Route、定价、审计）需要在写入 PostgreSQL 后可靠地通知异步链路。直接双写 PostgreSQL 和 Kafka 会出现“数据库成功、Kafka 失败”或反过来的不一致。

数据面请求量高，gateway 又不能直接访问 PostgreSQL；不能把 Debezium 放进请求关键路径。

## Decision

1. 控制面使用 transactional outbox：
   - 领域表变更和 `outbox` 插入在同一个 PostgreSQL 事务中完成；
   - Debezium 捕获 `outbox` 表变更，通过 Kafka Connect 写入 `hyperllm.config.v1`、`hyperllm.audit.v1` 等 topic；
   - 应用不主动轮询 outbox 发 Kafka。
2. `outbox` 记录至少包含事件 ID、聚合类型、聚合 ID、事件类型、payload、创建时间；发布完成后按保留策略清理。
3. Debezium 只服务控制面和异步链路：
   - gateway 不读 outbox；
   - gateway 不因 Debezium 延迟而阻塞；
   - 配置变更通过快照版本传播，gateway 只读快照。
4. 数据面 usage 事件由 gateway 异步写 Kafka，不写 PostgreSQL，也不写 outbox；Kafka 发送失败时的本地缓冲/降级策略由 gateway 实现，不能反向阻塞 SSE。
5. worker 在 PostgreSQL 内完成账本结算后，可以在同一事务写 outbox，用于发布 billing 事件。
6. 所有消费者按 `event_id` 或业务幂等键去重；outbox 重放不能产生重复副作用。

## Consequences

- outbox 表会短期增长，需要索引和清理任务。
- Debezium/Kafka Connect 成为控制面异步链路的一部分，但不影响请求关键路径。
- 控制面变更到 gateway 生效存在秒级延迟，必须通过快照版本和监控暴露。
- 数据面 usage 与控制面 outbox 是两条不同链路，排障时需要区分。

## Alternatives

- **应用双写 PostgreSQL 和 Kafka**：无法保证原子性，拒绝。
- **应用轮询 outbox 并发送 Kafka**：可行但重复实现 Debezium 能力，且增加轮询负载，拒绝。
- **gateway 直接写 PostgreSQL outbox**：违反数据面不访问 PostgreSQL 的约束，拒绝。
- **把 Debezium 放进请求路径**：增加延迟和故障面，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0008-kafka-topics-event-schema.md`
- `docs/adr/0010-config-snapshot-atomic-switch.md`
