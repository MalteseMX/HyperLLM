# 0006. 预付费钱包、Redis 预占与单一账本表

- Status: Accepted
- Date: 2026-10-14

## Context

本期只做预付费，不接入支付系统和发票系统。请求开始前必须确认 Workspace 有足够余额；流式请求可能持续很久，不能等到全部结束才检查余额。

当前处于记账早期，不做 lease、分区、复式账本、独立 outbox 或按钱包聚合等优化。先用最简单的结构保证：Redis 预占、请求结束追加一条账本记录、worker 异步批量扣费。

## Decision

1. 每个 Workspace 有一个钱包；v1 每个 Workspace 只使用一种币种。
2. 请求开始时，gateway 用 Redis Lua `hold_reserve` 预占预估金额：
   - 写 `hyperllm:{env}:hold:{requestId}`；
   - 扣减 `hyperllm:{env}:wallet:{workspaceId}:available`；
   - hold 必须带 TTL，不允许永久 key。
3. 请求结束时，gateway 根据上游返回的 `input`、`output`、`cache_read`、`cache_write` 和请求开始时固定的 `price_version` 计算实际费用，然后向唯一的 `ledger` 表追加一行，同时记录预占金额 `held_amount` 和实际金额 `amount`。
4. `ledger` 是单一 append-only 账本表，早期不拆分 transaction/entry，也不建独立 outbox：
   - `id`（UUIDv7）
   - `seq`（bigserial，唯一，worker 顺序用）
   - `request_id`（唯一，幂等键）
   - `wallet_id`
   - `workspace_id`
   - `price_version_id`
   - `usage`（input/output/cache_read/cache_write）
   - `held_amount`
   - `amount`
   - `created_at`
5. gateway 对 PostgreSQL 只做这一条 `INSERT`，不更新余额、不更新账本、不写其他表。写入失败时本地重试并告警。
6. Debezium 捕获 `ledger` 插入并发布到 Kafka；worker 批量消费后按钱包扣费：
   - 同一钱包按 `last_applied_ledger_seq` 幂等；
   - `wallet_balance.balance = balance - amount`；
   - 更新 `last_applied_ledger_seq`；
   - 提交后释放 Redis hold，并调整 available。
7. 用户余额只允许增减，不允许直接设置：
   - 所有余额变化使用 delta；
   - 管理后台调账也追加一条 ledger 记录，不直接改余额。
8. 超支是系统级准入策略，不是钱包或用户配置：
   - 预占检查 `available + system_limit >= estimated_cost`；
   - 普通用户 `system_limit = 0`：余额扣到 0 或负数后，新的预占必须失败；
   - 已建立的流继续；
   - 实际费用可能大于预占，结算后允许余额变成负数（例如 `-0.02`），这是预占与实际不一致的结果，不是新的准入额度；
   - 余额为负后，所有新预占都失败，直到充值；
   - `wallet_balance.balance` 不加非负约束，负余额由准入检查兜底。
9. 早期接受以下限制：
   - `ledger` 不分区；
   - 不做按钱包批量聚合；
   - 不做独立 outbox；
   - 不做 lease；
   - gateway 完成路径依赖一次 PostgreSQL insert。

## Consequences

- 实现简单，账本结构只有一张表，便于早期验证。
- ledger 表会快速增长，后续需要分区、归档或聚合。
- gateway 在请求完成时依赖 PostgreSQL；写入失败必须重试，不能静默丢账。
- worker 批量扣费滞后时，hold 会继续占用余额，表现为偏保守。
- 实际费用超过预占时可能产生小额负余额；系统额度只控制准入，不硬性截断结算。
- Debezium/Kafka 延迟不影响 gateway，但会延迟余额更新。

## Alternatives

- **复式账本 + transaction/entry 拆分**：更严谨，但早期实现成本高，暂缓。
- **独立 outbox**：增加一张表和一个生产者，早期直接用 ledger 表作为事实来源，暂缓。
- **lease / 本地聚合**：适合更大规模，但本期不做优化，暂缓。
- **Redis 作为余额事实来源**：重启和驱逐会丢账，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0007-redis-keys-lua-rate-limits.md`
- `docs/adr/0009-ledger-debezium-boundary.md`
- `docs/adr/0011-single-ledger-table-indexes.md`
- `docs/adr/0012-redis-aof-recovery-hold-rebuild.md`
