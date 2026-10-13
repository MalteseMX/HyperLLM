# 0009. 单一账本表与 Debezium 边界

- Status: Accepted
- Date: 2026-10-14

## Context

记账早期不做独立 outbox，也不做按钱包聚合。gateway 在请求结束时追加一条账本记录，worker 异步批量扣费。

需要一个简单、可靠的异步边界，同时不能把 Debezium 放进请求关键路径。

## Decision

1. 早期不建独立 outbox；唯一的 `ledger` 表同时承担账本事实和异步事件源。
2. gateway 只向 `ledger` 追加记录，不更新账本、不更新余额、不写其他表。
3. Debezium 捕获 `ledger` 表插入，发布到 Kafka `hyperllm.billing.v1`；worker 消费后批量扣费。
4. Debezium 不在请求关键路径：
   - gateway 不等待 Debezium；
   - Debezium/Kafka 延迟不阻塞 SSE；
   - `ledger` 表保留记录，worker 可以追赶。
5. 控制面配置不使用 `ledger` 表；配置通过快照版本传播，和记账链路分开。
6. 早期由 `ledger.request_id` 唯一约束和 worker 的 `last_applied_ledger_seq` 保证幂等；重复 Kafka 事件不会重复扣费。
7. 后续如果出现吞吐或 schema 演进问题，再引入独立 outbox、分区或聚合；本期不做。

## Consequences

- 少一张 outbox 表，链路更短。
- Debezium 直接依赖 `ledger` 表结构；改表会影响事件契约，需要谨慎。
- `ledger` 表既是账本又是事件源，保留和清理策略必须同时考虑 worker 消费进度。
- Kafka/Debezium 故障时账本仍然写入，恢复后 worker 追赶；不会因为异步链路阻塞请求。

## Alternatives

- **独立 outbox 表**：更解耦，但早期增加维护面，暂缓。
- **gateway 直接发 Kafka**：无法保证账本和事件一致，拒绝。
- **Kafka 事务**：复杂度高，早期不做，拒绝。
- **Debezium 同步调用**：进入请求路径，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
- `docs/adr/0008-kafka-topics-event-schema.md`
- `docs/adr/0011-single-ledger-table-indexes.md`
