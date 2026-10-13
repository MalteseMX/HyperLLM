# 0007. Redis key、Lua 原子操作与限流

- Status: Accepted
- Date: 2026-10-14

## Context

gateway 默认不访问 PostgreSQL；记账早期只允许向 `ledger` 追加（见 `0006`、`0009`），缓存 miss 时允许做只读回填。请求关键路径上的 API Key 校验缓存、限流、钱包冻结和配置快照读取仍由 Redis 承担。多个 Redis 操作如果拆成多次往返，会产生竞态和额外延迟。

Redis 同时承载缓存、计数器和计费 reservation，必须区分哪些数据可以从 PostgreSQL 恢复，哪些不能。

## Decision

1. Redis key 使用统一命名空间：
   - `hyperllm:{env}:auth:key:{keyHash}`
   - `hyperllm:{env}:rate:{scope}:{id}:{window}`
   - `hyperllm:{env}:wallet:{workspaceId}:available`
   - `hyperllm:{env}:hold:{requestId}`
   - `hyperllm:{env}:config:snapshot:current`
   - `hyperllm:{env}:config:snapshot:{version}`
2. 所有写操作通过版本化 Lua 脚本完成，脚本按操作命名并返回可判定的错误码：
   - `hold_reserve`：校验 `available + system_limit >= estimated_cost`、创建 hold、扣减 available；
   - `hold_settle`：按 request_id 幂等结算，允许实际费用大于预占，结算后余额可为负；
   - `hold_release`：释放未使用金额；
   - 限流与并发计数器使用独立脚本。
   `system_limit` 来自配置快照的系统级准入额度，不允许用户或 Workspace 自行设置。
3. 限流采用 token bucket 处理 RPM/TPM，并发使用整数计数器；作用域至少覆盖 API Key、Project、Workspace、ModelGroup、Provider。
4. API Key 缓存保存 key hash 到 Project/Workspace/状态的最小投影；撤销通过版本号或短 TTL 传播，不缓存明文 key。
5. 配置快照使用独立 key；当前指针只指向完整快照，不把配置拆成多个可独立变更的 key。
6. 所有缓存 key 设置 TTL；计费和 hold key 不依赖 TTL 作为正确性机制，过期由 worker 对账释放。
7. API Key 或钱包 key miss 时，通过只读 PG 查询回填；同一 key 使用 single-flight，避免并发请求同时击穿。配置快照不做逐 key 回填，缺失时 gateway 不就绪。
8. 失败语义：
   - 钱包 reserve 失败时拒绝新请求，不做无冻结转发；
   - 只读回填失败时拒绝新请求；
   - 限流 Redis 失败时优先使用本地应急限流器；本地也无法判定时拒绝请求；
   - 配置快照不可用时 gateway 不就绪，不使用空配置继续服务。

## Consequences

- Lua 脚本需要版本管理和单测，脚本变更必须保持参数与返回码兼容。
- 单 Redis 实例下，所有租户共享内存；需要监控 key 数量、内存和热点。
- 限流计数器在 Redis 重启后可能重置；这是有意的精度取舍，需在文档中声明。
- 早期计费 hold 只存在于 Redis；Redis 丢失时进行中的 hold 无法重建，这是接受的限制（见 `0012`）。
- 系统准入额度只限制新预占；实际扣费超出预占时，余额可以短暂为负，之后所有新预占失败。

## Alternatives

- **每次请求多次 Redis 往返**：竞态和延迟不可接受，拒绝。
- **用 Redis 做唯一账本**：持久性和审计不满足，拒绝。
- **所有限流都 fail-open**：会放大上游压力，拒绝。
- **把配置拆成多个 key 增量更新**：gateway 可能读到不一致快照，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
- `docs/adr/0010-config-snapshot-atomic-switch.md`
- `docs/adr/0012-redis-aof-recovery-hold-rebuild.md`
