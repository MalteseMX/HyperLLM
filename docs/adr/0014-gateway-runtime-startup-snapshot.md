# 0014. Gateway v1 运行时、启动快照与交付切片

- Status: Accepted
- Date: 2026-10-14

## Context

Gateway 是数据面，负责在单机 4C8G 上承载 10,000 个并发 SSE，并把 OpenAI Chat、
OpenAI Responses、Anthropic Messages 三种入站协议统一转换为 IR，再转换为任意
上游协议。

ADR 0010 规定 gateway 通过 Redis 读取 worker 构建的配置快照。当前阶段 worker
尚未实现，Redis 快照链路也不存在。v1 改为 gateway 启动时从 PostgreSQL 读取配置、
构建进程内快照；这是有意的阶段性简化，不改变后续由 worker 原子发布快照的方向。

同时明确 v1 的边界：不做自定义背压、不做观测指标、不做结构化日志、不做安全
加固；但不得在 Reactor Netty event loop 上执行阻塞调用。

## Decision

1. Gateway 启动时从 PostgreSQL 读取 Provider、ProviderModel、ModelGroup、
   DownstreamModel、Route 和当前生效价格，构建不可变 `GatewaySnapshot`：
   - 快照只在启动时构建一次；
   - 构建失败或为空时启动失败；
   - 启动后不再读取配置表；
   - 配置变更通过重启 gateway 生效。
2. 快照包含：
   - Provider 及其加密凭证、密钥版本；
   - ProviderModel、ModelGroup、DownstreamModel、Route；
   - 每个 DownstreamModel 启动时解析出的生效价格版本；
   - 系统级记账准入额度。
3. API Key 使用 `sk-` 格式，gateway 只保存和查询 SHA-256 hash：
   - 优先读 Redis `auth:key` 缓存；
   - miss 时在 boundedElastic 上只读 PostgreSQL 回填；
   - 认证结果包含 API Key、Project、Workspace、Wallet 的最小投影。
4. 所有入站/出站协议仍走 IR，不做字节透传。Gateway 提供：
   - `POST /v1/chat/completions`
   - `POST /v1/responses`
   - `POST /v1/messages`
5. v1 计费估算不引入 tokenizer：
   - 输入 token 按请求体字符数除以 `charsPerToken` 启发式估算；
   - 缓存命中率按 `cacheHitRate` 假设，估算输入中只有 `1 - cacheHitRate`
     作为净输入 token 按 input 单价计费，其余按 cache_read 单价计费；
   - 输出 token 使用固定 `outputTokens`；
   - 三个参数都通过环境变量配置；
   - 上游返回 usage 时以上游 usage 为准；上游未返回 usage 时使用同一套估算，
     ledger 标记 `usage_source=estimated`。
6. 计费链路：
   - 请求开始用固定价格版本估算并执行 Redis `hold_reserve`；
   - 请求结束追加一条 `ledger`，然后 `hold_settle`；
   - Gateway 不更新 `wallet_balance`；
   - 首字节前失败释放 hold；
   - ledger 写入失败重试并告警。
7. v1 明确不做：
   - 自定义背压和慢客户端窗口；
   - Prometheus/OpenTelemetry 指标和结构化日志；
   - SSRF、CORS、TLS 等安全加固；
   - 配置热更新。
8. 实现按六个提交切片推进，每个切片一个提交：
   1. Gateway 骨架 + 启动数据库快照；
   2. API Key 认证 + OpenAI Chat 非流式链路；
   3. SSE 流式链路 + protocol 错误写出；
   4. Redis hold + 估算计费 + ledger/settle；
   5. 3×3 协议矩阵；
   6. 路由、能力过滤、首字节前重试、超时、取消与最终测试。

## Consequences

- Gateway 启动依赖 PostgreSQL；数据库不可用时 gateway 不启动。
- 价格和路由变更需要重启 gateway，控制面变更不会立即生效。
- 快照逻辑与 ADR 0010 的 worker/Redis 快照不同；0010 被本 ADR 取代，后续若恢复
  worker 快照，需要新增 ADR。
- 估算计费会导致预占与实际费用不一致；实际 usage 优先，负余额仍由
  `wallet_balance` 和准入策略处理。
- 不做背压意味着不额外保证慢客户端行为；只保证不阻塞 event loop。
- 不做观测和安全意味着 v1 只适合受控环境，生产加固需要后续 ADR。

## Alternatives

- **坚持 ADR 0010 的 Redis 快照**：worker 未实现，会阻塞 gateway；v1 拒绝。
- **Gateway 每次请求查 PostgreSQL**：请求路径阻塞且放大数据库压力，拒绝。
- **引入 tokenizer 精确估算**：增加依赖和 CPU 成本，v1 拒绝。
- **上游无 usage 时按预占金额结算**：无法反映 cache/输出差异，v1 拒绝。
- **先做完整观测/安全/背压**：会推迟协议和计费主链路，v1 拒绝。

## References

- `docs/adr/0001-canonical-ir.md`
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
- `docs/adr/0007-redis-keys-lua-rate-limits.md`
- `docs/adr/0009-ledger-debezium-boundary.md`
- `docs/adr/0010-config-snapshot-atomic-switch.md`
- `docs/adr/0011-single-ledger-table-indexes.md`
- `docs/adr/0013-domain-model-and-jooq-persistence.md`
