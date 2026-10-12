# 0012. Redis AOF、恢复与 hold 重建

- Status: Accepted
- Date: 2026-10-12

## Context

Redis 承载 API Key 缓存、限流计数器、钱包 available 和 hold。它不是账本事实来源，但 gateway 在 Redis 不可用或数据丢失时不能继续做无依据的计费转发。

Redis 重启后，hold 和 available 必须与 PostgreSQL 中未结算记录一致；限流计数器可以接受精度损失。

## Decision

1. PostgreSQL 是账本、hold 和 usage 的最终事实来源；Redis 中的计费状态必须可以从 PostgreSQL 重建。
2. Redis 启用 AOF，`appendfsync everysec`；RDB 可作为辅助快照。允许丢失最后一秒的缓存/计数，不允许把 Redis 当作账本。
3. 使用 `maxmemory-policy noeviction`，避免 hold、配置快照等关键 key 被静默驱逐；通过监控和容量规划处理内存压力。
4. 启动/恢复流程：
   - worker 从 PostgreSQL 读取未结算和未过期 hold；
   - 按 Workspace 重建 available 和 hold key，使用 Lua 原子写入；
   - 重建完成后写入 billing ready 标记；
   - gateway 在 ready 之前拒绝新的计费请求（返回 503），已有流继续；
   - 配置快照重新加载，API Key 缓存按需回填。
5. hold 重建按 `request_id` 幂等；已结算、已释放、已过期的 hold 不重建为 OPEN。
6. 限流计数器不重建，Redis 重启后从零开始；这是可接受的短时精度损失，但需要监控异常流量。
7. v1 使用单 Redis 实例 + AOF；Redis 高可用/哨兵/集群不在本期范围。

## Consequences

- Redis 故障会导致新计费请求短暂不可用，这是正确的失败方向。
- `noeviction` 下内存耗尽会写失败，需要提前告警和扩容。
- worker 的重建逻辑必须与 reserve/settle/release 脚本保持同一语义。
- 限流精度在重启后短时下降，不能用于强一致的配额承诺。

## Alternatives

- **Redis 作为账本事实来源**：持久性和审计不满足，拒绝。
- **不启用 AOF，完全冷启动**：恢复窗口过长，拒绝。
- **允许 LRU 驱逐关键 key**：会破坏计费和配置一致性，拒绝。
- **Redis 不可用时 fail-open**：会无冻结转发，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
- `docs/adr/0007-redis-keys-lua-rate-limits.md`
- `docs/adr/0010-config-snapshot-atomic-switch.md`
