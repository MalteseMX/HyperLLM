# 0012. Redis AOF、恢复与 hold 处理

- Status: Accepted
- Date: 2026-10-14

## Context

Redis 承载 API Key 缓存、限流计数器、钱包 available 和 hold。早期 hold 只保存在 Redis，不落 PostgreSQL；账本和 `wallet_balance` 才是持久事实。

Redis 重启或数据丢失时，不能继续用不可信的 available 做无依据的计费转发。

## Decision

1. PostgreSQL 的 `ledger` 和 `wallet_balance` 是持久事实来源；Redis hold 是准入预占，不是账本。
2. Redis 启用 AOF，`appendfsync everysec`；RDB 可选。允许丢失最后一秒的缓存/计数。
3. 使用 `maxmemory-policy noeviction`，避免 hold、钱包 available、配置快照等关键 key 被静默驱逐。
4. 所有 Redis key 必须有 TTL，不允许永久 key；hold 的 TTL 覆盖最大流时长和 worker 处理延迟。
5. 请求结束时 worker 扣费成功后释放 hold：
   - 调用 Lua `hold_settle(request_id, actual_amount)`；
   - 释放预占差额；
   - 重复调用幂等。
6. Redis 重启/丢失后的早期恢复：
   - gateway 对新计费请求 fail closed；
   - worker 先处理 ledger 中 `seq > last_applied_ledger_seq` 的记录；
   - 用 `wallet_balance` 重建 available；
   - 重建完成后恢复新请求；
   - 已建立的流继续。
7. 早期 hold 不落 PostgreSQL，因此 Redis 丢失时进行中的 hold 无法重建；这是接受的限制。系统准入额度只限制新预占，结算差额可能让余额短暂为负，之后所有新预占失败。
8. 限流计数器不重建，Redis 重启后从零开始；这是可接受的精度损失。
9. v1 使用单 Redis 实例 + AOF；Redis 高可用/哨兵/集群不在本期范围。

## Consequences

- Redis 故障会导致新计费请求短暂不可用，这是正确的失败方向。
- `noeviction` 下内存耗尽会写失败，需要监控和容量规划。
- 进行中的 hold 在 Redis 丢失后无法恢复，可能产生小幅负余额；之后新预占会被拒绝。
- worker 扣费成功但 Redis 释放失败时，hold 到期后需要人工/定时对账。

## Alternatives

- **hold 落 PostgreSQL**：更可靠，但增加写路径和表，早期不做，暂缓。
- **Redis 作为账本事实来源**：持久性和审计不满足，拒绝。
- **不启用 AOF**：恢复窗口过长，拒绝。
- **允许 LRU 驱逐关键 key**：会破坏计费和配置一致性，拒绝。
- **Redis 不可用时 fail-open**：会无冻结转发，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
- `docs/adr/0007-redis-keys-lua-rate-limits.md`
- `docs/adr/0010-config-snapshot-atomic-switch.md`
