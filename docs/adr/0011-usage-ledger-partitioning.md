# 0011. usage/ledger 分区、索引与保留

- Status: Accepted
- Date: 2026-10-12

## Context

usage、账本和审计是持续增长的大表。按 request_id 去重需要全局唯一性，但 PostgreSQL 分区表的唯一约束必须包含分区键；如果直接用 `created_at` 分区，`request_id` 无法单独唯一。

查询模式主要是按 Workspace/Project/钱包加时间范围，以及按 request_id 做幂等结算。

## Decision

1. 高增长事实表按月范围分区：
   - `usage_record` 按 `created_at` 月分区；
   - `ledger_entry` 按 `created_at` 月分区；
   - `audit_log` 按 `created_at` 月分区。
2. 幂等键放在不分区的小表中：
   - `credit_hold.request_id` 唯一；
   - `ledger_transaction.request_id` 唯一，transaction header 不分区；
   - `usage_dedup.request_id` 唯一，用于 usage 消费去重。
3. 主要索引：
   - `usage_record(workspace_id, created_at)`、`usage_record(project_id, created_at)`；
   - `ledger_entry(transaction_id)`、`ledger_entry(wallet_id, created_at)`；
   - `audit_log(workspace_id, created_at)`、`audit_log(actor_id, created_at)`；
   - `outbox(published_at, id)`。
4. 不创建低选择度或重复覆盖的索引；新增索引必须有对应查询和容量评估。
5. 保留策略以“删除整个分区”为主，不对大表做逐行删除；usage/ledger/audit 保留窗口分别配置。
6. 分区创建由迁移或定时任务提前完成，不能等到写入时才发现下个月分区不存在。

## Consequences

- 全局幂等需要额外的小表和事务，但避免了分区表唯一约束的限制。
- 时间范围查询可以利用分区裁剪；跨大时间范围查询仍需限制。
- 分区维护成为运维任务，需要监控未来分区是否已创建。
- 删除旧分区很快，但归档和审计留存需要额外流程。

## Alternatives

- **不分区**：大表 vacuum、索引和删除成本过高，拒绝。
- **按 request_id hash 分区**：失去时间范围裁剪，且 Workspace 查询变差，拒绝。
- **在分区表上建 `(request_id, created_at)` 唯一约束**：不能保证 request_id 全局唯一，拒绝。
- **逐行删除历史数据**：会产生大量 bloat，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0005-tenancy-id-and-migrations.md`
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
