# 0008. Kafka topic、事件 envelope 与版本兼容

- Status: Accepted
- Date: 2026-10-14

## Context

usage、billing、config、audit、health 五类事件需要进入 Kafka。生产者和消费者会独立发布，事件 schema 必须能演进；本期没有单独的 Schema Registry，事件仍需要可校验的版本和兼容规则。

不同事件对顺序、保留和重放的要求不同，不能使用同一套 topic 配置。

## Decision

1. v1 topic：
   - `hyperllm.usage.v1`
   - `hyperllm.billing.v1`
   - `hyperllm.config.v1`
   - `hyperllm.audit.v1`
   - `hyperllm.health.v1`
   早期记账只使用 `billing`：Debezium 捕获 `ledger` 插入并发布到该 topic；`usage` 预留给后续直接上报 usage 的场景。
2. 所有事件使用统一 envelope：
   - `event_id`（UUID，消费者去重）
   - `event_type`
   - `schema_version`（整数）
   - `occurred_at`
   - `producer`
   - `workspace_id`（可空，平台级事件为空）
   - `request_id`（可空）
   - `payload`
3. 事件编码使用 UTF-8 JSON。消费者校验必填字段，忽略未知的可选字段；生产者不得复用字段名表达不同语义。
4. 兼容规则：
   - 只做向后兼容的增量字段；
   - 删除字段、改类型、改语义必须升级 `schema_version` 或新建 topic 后缀；
   - 破坏性变更使用 `.v2` topic，不原地改 `.v1`。
5. 分区键：
   - `billing` 按 `wallet_id`，保证同钱包扣费顺序；
   - `usage`、`audit` 按 `workspace_id`；
   - `health` 按 provider ID；
   - `config` 使用固定 key，保证快照事件顺序。
6. 投递语义为 at-least-once；消费者必须按 `event_id` 或业务幂等键去重，不依赖 Kafka 事务。
7. 保留策略：
   - `config` 使用 compacted topic，保留最新快照；
   - `usage`、`billing` 使用时间保留；
   - `audit` 保留时间更长；
   - `health` 使用短保留，主要用于观测和告警。

## Consequences

- 没有 Schema Registry 时，兼容性依赖代码评审和契约测试。
- JSON 比二进制编码更大，但更容易排障和跨语言消费。
- 按 Workspace 分区会把大租户集中到单个 partition，需要监控倾斜。
- 消费者必须实现幂等，重复事件是正常情况。

## Alternatives

- **Avro + Schema Registry**：当前技术栈未包含，增加运维面，暂不采用。
- **所有 topic 共用一个 schema**：字段耦合且无法独立演进，拒绝。
- **exactly-once Kafka 事务**：复杂度高，v1 用幂等消费者替代，拒绝。
- **按 request_id 分区所有事件**：同 Workspace 失去顺序，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0009-ledger-debezium-boundary.md`
