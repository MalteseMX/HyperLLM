# HyperLLM 后端研发 TODO 清单

本文档跟踪 HyperLLM Go 后端各分层模块的实施状态（按 `docs/` 设计文档执行；**本清单不含 `benchmark/` 压测与 `frontend/` 前端任务**）。

---

## 里程碑 0：基础文档、迁移基线与配置（已完成 + 配置补全）

- [x] `docs/` 全册定稿（`snake_case` 契约、四层架构、`sqlc + goose` 规范）
- [x] 仓库根目录 `README.md` 与 `CONTRIBUTING.md`
- [x] PostgreSQL 18 基线迁移 `backend/migrations/00001_init.sql`、`embed.go`
- [x] `internal/infra/postgres/{pool,tx}.go`、`internal/infra/postgres/migrator` 与 `cmd/migrate`（`up` / `status` / `down`）
- [x] ClickHouse `infra/clickhouse/001_request_log.sql`
- [x] `.env.example` 与 `internal/config` 完整 `HYPERLLM_*` 配置加载与校验

---

## 里程碑 1：第 1 层核心核（零外部 I/O）

### 1.1 `internal/domain`
- [x] 核心枚举与领域实体（账号、工作区、工作区成员、项目、API Key、供应商、上游模型、模型组、对外模型、路由、价格版本、钱包、调账流水、审计条目）
- [x] `Money`（`int64` $10^{-8}$）十进制字符串精确解析/格式化（禁 `float64`）、128 位 `CalculateCost`、准入判定 `CanReserve`
- [x] 64 位 SWAR `CountUTF8CodePoints` 与 `BillingEstimator` 预扣拆分
- [x] 统一领域错误哨兵（`ErrValidation`、`ErrUnauthenticated`、`ErrForbidden`、`ErrNotFound`、`ErrConflict`、`ErrUnprocessable`、`ErrSecondFactorRequired`、`ErrInsufficientBalance`、`ErrServiceUnavailable`）
- [x] 单元测试覆盖定点数边界、溢出防护、SWAR 码点、准入规则

### 1.2 `internal/crypto`
- [x] `PasswordHasher`（PBKDF2-HMAC-SHA256，210,000 次迭代，16B 随机盐，常量时间比对）
- [x] `CredentialCipher`（AES-256-GCM 多版本密钥环，支持无密钥启动降级返回不可用错误）
- [x] `TOTP`（RFC 6238，20B Base32 无填充，`otpauth://` URI，`{-1,0,+1}` 时间窗口容差）
- [x] `RecoveryCodes`（10×10 无模偏差 32 字符表 + SHA-256 摘要）
- [x] `Tokens`（32B `RawURLEncoding` + SHA-256）与 `APIKeyGenerator`（`sk-` + 48 位拒绝采样）
- [x] 单元测试覆盖全部密码学原语、错误密文、时间漂移与模偏差校验

---

## 里程碑 2：基础设施适配器层（`internal/infra/*`）

### 2.1 `internal/infra/postgres`
- [x] 补全 `queries/*.sql`：`accounts.sql`、`tenants.sql`、`catalog.sql`、`gateway_read.sql`、`wallet.sql`、`audit.sql`
- [x] 运行 `sqlc generate` 与 `sqlc vet` 生成 `sqlcdb/`
- [x] 仓储薄封装（`account_repo.go`、`tenant_repo.go`、`catalog_repo.go`、`wallet_repo.go`、`audit_repo.go`、`gateway_repo.go`）
- [x] 集成测试验证查询、唯一冲突映射、`FOR UPDATE` 锁与回滚

### 2.2 `internal/infra/redis`
- [x] `KeyBuilder`（`hyperllm:{env}:...` 与合法性校验）
- [x] 4 个内嵌 Lua 脚本（`hold_reserve.lua`、`hold_settle.lua`、`hold_release.lua`、`wallet_adjust.lua`）与自动重加载
- [x] `AuthCache`（API Key 鉴权 JSON 缓存读写与单个/批量 `DEL` 失效）
- [x] `WalletStore`（`singleflight` 冷加载 `SET NX EX`、预扣/结算/释放/调账封装）
- [x] `ConfigPubSub`（发布与订阅 `hyperllm:{env}:config:reload`）
- [x] 本地 Redis 集成测试

### 2.3 `internal/infra/kafka`
- [x] `BillingSettlementEvent` 与 `RequestLogEvent` 全 `snake_case` 契约结构体
- [x] 基于 `twmb/franz-go` 的幂等 Producer（`acks=all` + LZ4，按 `wallet_id` / `workspace_id` 分区）
- [x] 手动提交 Offset 的 Batch Consumer 封装
- [x] 本地 Kafka 集成测试

### 2.4 `internal/infra/clickhouse`
- [x] HTTP 客户端：Gzip 压缩 `FORMAT JSONEachRow` 批量写入 `hyperllm.request_log`
- [x] 参数化查询（`{name:Type}` + `LIMIT limit+1 OFFSET offset` 免 `COUNT(*)` 分页）
- [x] 本地 ClickHouse 集成测试

### 2.5 `internal/infra/archive`
- [x] `aws-sdk-go-v2/service/s3`（Path-Style）初始化：Bucket 检查/创建与三级 Lifecycle 规则（90d / 7d / 30d）
- [x] `SegmentArchiveBundler`（`standard`/`zdr`/`zdr_flagged` 三实例、64MiB 背压、2MiB/50ms Zstd Level 1 微块、100MiB/30s `.part`->`.ready` 轮转、启动恢复与 15s 重试、优雅停机）
- [x] `Reader.ReadPayload`（二级 Byte-Range 读取、解压防炸弹校验、同块零额外请求合并、ZDR 7天请求体过期宽容返回）
- [x] 单元测试与本地 RustFS 集成测试

---

## 里程碑 3：控制面应用服务与双端 HTTP API

### 3.1 `internal/service/*`
- [x] `service/audit`：`AuditRecorder.RecordTx` 与条件互斥分页查询
- [x] `service/auth`：邮箱归一化、Bootstrap `super_admin`、登录 428 状态机、锁定策略、Token 单次轮换、TOTP 绑定/确认、恢复码单次核销
- [x] `service/tenant`：用户/工作区/成员/项目/API Key 全生命周期、`super_admin` 与 `owner` 最后一人保护、写后缓存失效
- [x] `service/catalog`：供应商/密钥旋转/规范化 `base_url`、上游模型、模型组、对外模型、路由、价格版本 + Redis Pub/Sub 广播
- [x] `service/billing`：钱包开通/状态管理（含失效缓存）/Redis 优先余额查询、PG 先提交后调 Lua 的调账服务、本地双文件轮转 `BillingWAL`（含启动恢复与 10k 背压）、Gateway 预扣结算服务、Worker 水位聚合扣账服务
- [x] `service/requestlog`：Admin/Console 共享 ClickHouse 检索（Console 自动剔除上游隐私字段，无 `archive` 依赖）
- [x] `service/payload`：Admin 专属原文调阅 + 强制写 `view_payload` 审计日志

### 3.2 `internal/transport/{ginx,adminhttp,consolehttp}` 与 `cmd/{admin,console}`
- [x] `ginx`：领域错误到 HTTP 状态码统一映射、`AdminAuthMiddleware`、`RequireSuperAdmin`、`UserAuthMiddleware`、`WorkspaceRoleGuard`
- [x] `adminhttp`：全部 63 个 `/v1/admin/*` 接口
- [x] `consolehttp`：全部 27 个 `/v1/console/*` 接口
- [x] `cmd/admin` 与 `cmd/console` 装配完整依赖、可选 `HYPERLLM_AUTO_MIGRATE`、Bootstrap 与优雅停机
- [x] 控制面端到端测试（含 RBAC、428、最后一名 Owner/SuperAdmin、ZDR 隔离、调账幂等与依赖边界）

---

## 里程碑 4：3×3 跨协议引擎（`internal/protocol`）

- [x] `CapabilityRegistry`（19 项能力与模型交集收敛）
- [x] `jsonx` 零分配 `Utf8Cursor`（位掩码必填/未知字段校验、`RawText` 原地转义/UTF-8 校验）
- [x] `RawText`、`Message` 构造不变量、`GroupToolTurns` / `SplitToolResults`
- [x] `ThinkingReplay` 隔离、请求级 `Instructions` 投影、Responses `output_index` 切分、四桶无重叠 `Usage` 归一化与还原
- [x] 字节级 `SseDecoder`（跨块 UTF-8 状态机、`\r\n` 拆包、64KiB 防膨胀）与 `SseWriter`
- [x] 3 大协议（`openai_chat`、`openai_responses`、`anthropic_messages`）同步与流式 Reader / Writer + `StreamEventValidator` + `StreamResponseAssembler`
- [x] 3×3 全矩阵（同步/流式/错误格式/并行工具/思考回放/能力拒绝）黄金测试

---

## 里程碑 5：数据面网关与异步 Worker

### 5.1 `internal/gateway/*`、`transport/gatewayhttp` 与 `cmd/gateway`
- [x] `gateway/snapshot`：`atomic.Pointer` 无锁快照、Redis Pub/Sub 200ms 去抖 + 30s 定时兜底、空库冷启动与失败保留旧快照
- [x] `gateway/router`：5 策略路由器（`priority_weighted`、`least_inflight`、`least_latency`、`cost_first`、`sticky_cache`）、CAS 并发限流、三态被动熔断器
- [x] `gateway/upstream`：高并发 `http.Transport`、首包前跨协议故障转移、流式逐帧空闲超时、下游写出 Deadline
- [x] `gateway/pipeline`：8 阶段单协程流水线、`MaxBytesReader`、`ExtractAPIKey`、`singleflight` 鉴权、两阶段 `RiskDetector`、收到 200 头即投递归档并释放 `req`/`rawBody`、客户端断连按部分输出结算
- [x] `transport/gatewayhttp`：`/v1/chat/completions`、`/v1/responses`、`/v1/messages` 与 `/healthz`、`/readyz`、`/metrics`（零 Gin 依赖）
- [x] `cmd/gateway` 完整装配与优雅停机

### 5.2 `internal/worker` 与 `cmd/worker`
- [ ] `hyperllm.billing.v1` 批量消费（2000 条 / 500ms）、水位锁 + 死锁排序净额合并 + `:batchexec` 事务入账 + 手动提交 Offset
- [ ] `hyperllm.usage.v1` 批量消费 + ClickHouse Gzip 批写 + 手动提交 Offset
- [ ] `cmd/worker` 完整装配与优雅停机

### 5.3 全链路端到端验证
- [ ] 控制面建数 $\rightarrow$ 网关 3×3 同步/SSE 转发 + 故障转移 $\rightarrow$ Redis 预扣结算 $\rightarrow$ Worker 落库 PG & ClickHouse $\rightarrow$ RustFS 归档 $\rightarrow$ Admin 调阅原文全链路测试
- [ ] 依赖隔离校验（`cmd/gateway` 无 `gin`/`goose`；`cmd/console` 无 `archive`/`payload`）、`go vet`、`golangci-lint` 全绿
