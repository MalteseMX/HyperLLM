# HyperLLM 研发 TODO 清单

本文档跟踪 HyperLLM Go 后端与 React 双管理前端各模块的实施状态（按 `docs/` 设计文档执行；**本清单不含 `benchmark/` 压测任务**）。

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
- [x] Responses reasoning `content` 字段顺序无关解析、空数组保留及回归/模糊测试
- [x] 三协议 SSE 显式终止、EOF 截断与终态后事件校验及分片模糊测试
- [x] OpenAI 工具参数字符串无损保留与 Anthropic 对象边界校验及模糊测试
- [x] Responses SSE 完成快照、最终 output、sequence_number 与模糊测试
- [x] Responses output_item.done 缺失或非法 item 的协议错误及模糊测试
- [x] Anthropic redacted_thinking opaque 数据回放及不可表达目标拒绝
- [x] Anthropic thinking、metadata 与 output_config 无损保留及跨协议拒绝
- [x] Anthropic custom tool strict 字段双向映射及字段顺序模糊测试
- [x] Anthropic custom tool cache_control、input_examples 与 eager_input_streaming 保留及跨协议拒绝
- [x] Anthropic system/message/tool-result 内容块 cache_control 同协议保留及跨协议拒绝
- [x] Anthropic 文本块 citations 请求与同步响应保留及跨协议拒绝
- [x] Anthropic SSE citations_delta 同协议保留及跨协议拒绝
- [x] Anthropic stop_reason、stop_sequence 与 stop_details 保留及语义拒绝
- [x] Responses 输出 annotations 同步、assistant 历史与 SSE 保留及跨协议拒绝
- [x] Anthropic SSE content block delta 与活动块类型校验及分片模糊测试
- [x] Anthropic SSE 消息阶段、block index 顺序及末尾开放工具块回放
- [x] 三协议 cache_write 总量、协议专属保留期细分及 thinking 用量映射
- [x] OpenAI Chat / Responses usage 必需总量字段及输入输出加和校验（同步与 SSE）
- [x] Anthropic 顶层 cache_control 同协议保留及跨协议拒绝
- [x] OpenAI Chat 未知、缺失或同步 null finish_reason 显式协议错误
- [x] Chat SSE error 信封与 Responses response.failed.error 细节映射
- [x] 全协议无状态边界、Responses 强制 store=false 与状态选项模糊测试
- [x] Codex Responses include、reasoning、text、缓存与服务选项同协议保留及跨协议拒绝
- [x] 复核三协议无状态请求契约：工具由客户端执行、后续请求携带所需历史；Responses 状态续接与服务端托管工具统一明确拒绝
- [x] 复核同步响应契约：三协议结束原因、Responses status、usage 必需字段与跨协议投影逐项对照官方对象定义
- [x] 复核 SSE 契约：三协议事件顺序、内容块与工具索引、思考回放、usage、错误事件和终止语义逐项对照官方事件定义
- [x] OpenAI Responses 同步 `status: failed` 进入网关失败路径，并从 `response.error` 构造结构化错误；不按成功响应结算
- [x] 校验 OpenAI Responses 同步 `status` 的缺省、`null`、终态、非终态、取消和未知值处理，并覆盖回归测试
- [x] 保留 OpenAI Responses `incomplete_details.reason`；Responses 同协议回放，`max_output_tokens`、`content_filter` 映射到可表达终止原因，`steered` 等原因跨协议明确拒绝
- [x] 修复 `FinishError` 的下游同步编码；Chat 和 Anthropic 当前 writer 默认映射会将其写成正常结束原因，需输出标准错误或明确返回协议错误
- [x] 防止 SSE `EventResponseCompleted(FinishError)` 被成功 writer 编码成正常完成；保留带原生语义的 Anthropic stop reason
- [x] 保留 OpenAI Responses `response.error.misalignment` 结构；Responses / Chat 同协议与跨 OpenAI 目标回放，Anthropic 目标明确返回能力错误
- [x] 补齐 Anthropic error shape：保留 `error.details.error_code`、顶层 `request_id` 和可扩展的 `error.type`；同协议完整回放，OpenAI 目标对无等价 details/request_id 明确返回能力错误
- [x] 增加 Codex 客户端工具循环回归：Responses function call、并行调用、客户端工具结果、后续请求历史与 reasoning 回放；保留 assistant message `phase`，跨 Chat/Messages 明确拒绝
- [x] 增加 Claude Code 客户端工具循环回归：Messages tool_use、客户端 tool_result、后续 assistant 回合及 thinking 签名回放；严格校验官方要求的 tool_use id/name/input、tool_result tool_use_id 和 thinking signature
- [x] 补齐三种错误协议到三种目标协议的 3×3 错误投影测试；OpenAI 标准错误与 misalignment 在两个 OpenAI 目标保留，Anthropic details/request_id 在 Messages 目标保留，跨协议不可表达的 code、param、details、request_id 明确拒绝
- [x] 重新运行同步与 SSE 3×3 矩阵及网关错误结算测试，覆盖上述新增终态和错误细节
- [x] 逐一运行 `backend/internal/protocol` 下所有 `Fuzz*` target，保存失败输入并记录各 target 结果
- [x] 运行 `go test ./...`、`go vet ./...`、`golangci-lint run`；`go test -race ./...` 在 `CGO_ENABLED=0` 时要求启用 cgo，启用后因环境缺少 `gcc` 无法启动，已记录该限制

---

## 里程碑 5：数据面网关与异步 Worker

### 5.1 `internal/gateway/*`、`transport/gatewayhttp` 与 `cmd/gateway`
- [x] `gateway/snapshot`：`atomic.Pointer` 无锁快照、Redis Pub/Sub 200ms 去抖 + 30s 定时兜底、空库冷启动与失败保留旧快照
- [x] `gateway/router`：5 策略路由器（`priority_weighted`、`least_inflight`、`least_latency`、`cost_first`、`sticky_cache`）、CAS 并发限流、三态被动熔断器
- [x] `gateway/upstream`：高并发 `http.Transport`、首包前跨协议故障转移、流式逐帧空闲超时、下游写出 Deadline
- [x] 上游 SSE Error 终态按错误结束流、释放预扣额度并记录熔断失败
- [x] `gateway/pipeline`：8 阶段单协程流水线、`MaxBytesReader`、`ExtractAPIKey`、`singleflight` 鉴权、两阶段 `RiskDetector`、收到 200 头即投递归档并释放 `req`/`rawBody`、客户端断连按部分输出结算
- [x] `transport/gatewayhttp`：`/v1/chat/completions`、`/v1/responses`、`/v1/messages` 与 `/healthz`、`/readyz`、`/metrics`（零 Gin 依赖）
- [x] `cmd/gateway` 完整装配与优雅停机

### 5.2 `internal/worker` 与 `cmd/worker`
- [x] `hyperllm.billing.v1` 批量消费（2000 条 / 500ms）、水位锁 + 死锁排序净额合并 + `:batchexec` 事务入账 + 手动提交 Offset
- [x] `hyperllm.usage.v1` 批量消费 + ClickHouse Gzip 批写 + 手动提交 Offset
- [x] `cmd/worker` 完整装配与优雅停机

### 5.3 全链路端到端验证
- [x] 控制面建数 $\rightarrow$ 网关 3×3 同步/SSE 转发 + 故障转移 $\rightarrow$ Redis 预扣结算 $\rightarrow$ Worker 落库 PG & ClickHouse $\rightarrow$ RustFS 归档 $\rightarrow$ Admin 调阅原文全链路测试
- [x] 依赖隔离校验（`cmd/gateway` 无 `gin`/`goose`；`cmd/console` 无 `archive`/`payload`）、`go vet`、`golangci-lint` 全绿

---

## 里程碑 6：双管理前端（React 19 + pnpm Workspace + Apple HIG）

### 6.1 `frontend/` Workspace 与 `frontend/shared`（`@hyperllm/shared`）
- [x] 初始化 `frontend/package.json`、`frontend/pnpm-workspace.yaml`（`shared` / `admin` / `console`）、统一 `typecheck` / `lint` / `test` / `build` 脚本与 `oxlint` 配置
- [x] Apple HIG 无边框亮度分层样式系统（Tailwind CSS v4 + `@theme inline` + `light-dark()` 语义 Token、`--bg-grouped` / `--bg-sidebar` / `--bg-cell` / `--bg-elevated`、Scroll-Edge `.apple-glass`、无障碍 `prefers-reduced-motion` / `prefers-reduced-transparency` / `prefers-contrast: more`、`scrollbar-color` 回退与 `skip-link`）
- [x] 零 FOUC 主题机制（`<meta name="color-scheme" content="light dark">` + `theme-init.js` + `ColorSchemeProvider` Smart Two-State 切换 / 菜单三态选择 / 跨标签页 `storage` 同步）
- [x] 基于 `@base-ui/react` 的 shadcn/ui Apple 定制原语（`Button`、`Card`、`Table`、`Input`、`Select`、`Switch`、`Dialog`、`AlertDialog`、悬浮圆角 `Sheet`、`DropdownMenu`、`Tooltip`、`Collapsible`、`Badge`、`Skeleton`、`Sonner`）
- [x] 通用业务与布局组件：`AppShell`（可折叠 `68px` Icon Rail + Scroll-Edge Liquid Glass Toolbar + 窄屏左侧 Sheet）、`CommandPalette`（`⌘K` Spotlight 毛玻璃命令面板）、`PageHeader`、`SegmentedControl`、`FilterBar`（`role="search"` + IME 安全防抖）、`StatusBadge`（色彩 + 图标 + 文案）、`DiagnosticSection`、`ConfirmDialog`、`UnsavedChangesDialog`、`PaginationBar`（免 `COUNT(*)` `has_more`）、`QueryErrorCard`（含 `request_id` 与重试）、`EmptyState`、`ReadonlyNotice`
- [x] 共享认证与协议工具：全 `snake_case` `APIEnvelope<T>` / `PageResult<T>` 客户端、内存 Access Token + `localStorage` Refresh Token + 单飞 401 `refreshPromise` 并发刷新重放、`AuthSplash`、支持 HTTP 428 `second_factor_required`（6 位 TOTP + 10 位恢复码）的 `LoginView`、右上角唤出的 `SecurityDrawer`（TOTP 配网/确认 + 恢复码生成）
- [x] 金融精度与通用 Hooks：零浮点十进制字符串金额格式化（去尾零保 2~8 位）、绝对本地时区时间格式化（`YYYY-MM-DD HH:mm:ss ±HH:MM`）、`middleTruncate`、`useUrlFilters`、`useUnsavedGuard`、`useClipboard`
- [x] `shared` 单元测试（Vitest：单飞 401 刷新、428 状态机、金额/时间格式化、主题切换、IME FilterBar）与 `apple-design/scripts/contrast.mjs` 全量 `>= 4.5:1` 校验

### 6.2 `frontend/admin`（Admin 运营控制面，全量 63 接口）
- [x] 工程骨架、Vite `/api -> :8081/v1/admin` 代理、路由守卫、认证集成（登录/428/刷新/登出/`SecurityDrawer`）与全量 63 接口强类型 `src/lib/api/admin.ts`
- [x] 租户与账号域：`工作区与账务`（列表/新建；详情页 `SegmentedControl` 切 概览与 ZDR 开关 / 成员管理含最后一名 `owner` 422 保护 / 项目与 API Key 吊销 / 钱包开通、状态切换与人工调账 `WalletAdjustDialog` + 调账流水 / 工作区请求日志）、`用户与管理员`（`SegmentedControl` 切 租户用户 / 平台管理员，含 `super_admin` 写权限门禁与最后一人 422 保护）
- [x] 模型与路由域：单页 `SegmentedControl` 分区管理——供应商 CRUD（`base_url` 规范化提示 + AES 密钥旋转/清空）、上游模型 CRUD 与 19 项能力开关、模型组（5 种路由策略）与对外模型及 Priority 路由分桶表、价格版本（`downstream`/`provider` 历史与未来定时生效价目）
- [x] 观测与审计域：`请求日志抽查`（ClickHouse 筛选检索 + 右侧悬浮 `PayloadInspectorSheet` 原文双栏抽查，明示 `view_payload` 审计并优雅处理 `request_body_expired: true` 与 `DiagnosticSection`）、`安全审计`（`workspace_id` 与 `actor` 互斥分段查询 + Before/After Diff 抽屉）
- [x] Admin 关键页面与交互单元测试（Vitest + Testing Library）

### 6.3 `frontend/console`（Console 租户控制面，全量 27 接口，物理 ZDR 隔离）
- [x] 工程骨架、Vite `/api -> :8082/v1/console` 代理、路由守卫、工作区上下文与三级 RBAC（`owner`/`admin`/`member`）门禁、全量 27 接口强类型 `src/lib/api/console.ts`（确保零 `payload`/`archive` 引用）
- [x] `概览与钱包`（侧栏顶部工作区切换器 + 新建工作区、工作区信息与 `admin`/`owner` 名称/`slug` 编辑、Redis 实时可用余额卡片；严禁暴露 `zdr_enabled`/`status` 修改入口）
- [x] `项目与 API Key`（项目列表/新建/编辑/归档；`admin`/`owner` 创建 Key 时居中 Dialog 唯一一次明文展示与复制确认 + 吊销二次确认；`member` 展示 `ReadonlyNotice`）
- [x] `请求日志`（脱敏 ClickHouse 筛选与 `has_more` 分页，无上游渠道字段、无原文抽查入口）
- [x] `可用模型`（活跃对外模型目录与能力详情）与 `工作区成员`（邮箱直邀、三级角色调整与最后一名 `owner` 422 保护）
- [x] 个人资料编辑（`PATCH /me`）与 `SecurityDrawer`（TOTP 配网/确认、恢复码生成）
- [x] Console 关键页面与 RBAC 单元测试（Vitest + Testing Library）

### 6.4 验收、联调与文档同步
- [x] 同步更新 `docs/control-plane-and-frontend.md`、`docs/README.md`、`README.md` 与 `CONTRIBUTING.md`（补充 `frontend/shared` workspace 说明与 `pnpm` 校验命令）
- [x] 全量静态与构建校验：`pnpm typecheck`（`tsc -b`）、`pnpm lint`（`oxlint`）、`pnpm test`（`vitest run`）、`pnpm build`、`contrast.mjs` 与 Console 零 `payload`/`archive` 依赖核验
- [x] 拉起本地 Go `admin` 与 `console` 控制面及 Vite 代理实测登录/428、工作区/目录路由/调账幂等与脱敏日志/密钥端到端 API 闭环
