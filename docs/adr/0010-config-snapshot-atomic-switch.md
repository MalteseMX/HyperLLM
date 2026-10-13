# 0010. 配置快照、版本与原子切换

- Status: Accepted
- Date: 2026-10-14

## Context

gateway 的配置读取不直接访问 PostgreSQL，但需要 Provider、ProviderModel、ModelGroup、Route、定价和能力信息。配置由控制面修改，worker 异步构建，gateway 在内存中使用。

如果 gateway 逐条读取配置 key，可能看到半更新的状态：新 Route 引用了尚未生效的 Provider，或价格与模型版本不一致。

## Decision

1. 配置以不可变快照为单位：
   - 快照包含 `version`、`generated_at`、`checksum` 和完整配置段；
   - 配置段至少包含 Provider、ProviderModel、ModelGroup、DownstreamModel、Route、价格版本、协议能力、限流配置，以及系统级记账准入额度。
2. worker 从 PostgreSQL 的一致性读事务构建快照，先写 `hyperllm:{env}:config:snapshot:{version}`，成功后再原子更新 `hyperllm:{env}:config:snapshot:current` 指针。
3. gateway 只通过 current 指针加载完整快照；校验版本、checksum 和必填段后才切换到新的内存引用。切换是单次引用替换，不允许逐段热更新。
4. 新版本加载失败时保留最后一个可用快照并告警；启动时没有可用快照则 gateway 不就绪。
5. 配置变更由控制面提交后通知 worker 重建快照；gateway 不监听单条配置变更，也不直接查询 PostgreSQL。
6. 快照中的价格是按生效时间解析后的结果；gateway 不自行拼接多个价格版本。
7. 快照大小必须有上限；超过上限视为构建失败，不发布部分快照。

## Consequences

- 每次配置变更都会生成一份完整快照，Redis 需要保留至少当前和上一份。
- 配置生效有秒级延迟，控制面需要显示快照版本和生成时间。
- gateway 启动依赖 Redis 中已有快照，部署顺序需要保证 worker 至少成功构建过一次。
- 快照校验失败时不能“尽力加载”，否则会产生部分配置。

## Alternatives

- **gateway 直接读 PostgreSQL**：违反数据面约束，且增加请求路径依赖，拒绝。
- **Redis 多 key 增量更新**：可能读到不一致状态，拒绝。
- **每个请求从 Redis 读取配置**：延迟和抖动不可接受，拒绝。
- **配置变更直接推送 gateway 内存**：多实例一致性差，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0007-redis-keys-lua-rate-limits.md`
- `docs/adr/0009-ledger-debezium-boundary.md`
