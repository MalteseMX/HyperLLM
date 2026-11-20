# 双控制面 API 契约、前端架构与压测实现指南

本文档规定 **Admin 运营控制面（`:8081`）**、**Console 租户控制面（`:8082`）** 的全 `snake_case` HTTP 接口协议、统一响应信封与分页契约、标准错误码、双 React 前端工程实现规范以及 Linux `io_uring` 压测套件的实现要求。

---

## 1. 控制面 Gin 传输层与通用 HTTP 协议规范

Admin（`internal/transport/adminhttp`）与 Console（`internal/transport/consolehttp`）共享 `internal/transport/ginx`（基于 **`github.com/gin-gonic/gin`** + **`go-playground/validator/v10`**），底层 HTTP 优雅停机复用无框架依赖的 `internal/transport/httpserver`。

### 1.1 Gin 引擎初始化、路由分组与参数绑定规范（`internal/transport/ginx`）

1. **引擎与标准中间件链**：
   - 使用 `gin.New()`（生产模式设为 `gin.ReleaseMode`）显式组装中间件链：`RequestIDMiddleware()` $\rightarrow$ `SlogAccessMiddleware()` $\rightarrow$ `EnvelopeRecoveryMiddleware()`（捕获 panic 并统一输出 `500 internal_error` 信封）；
   - 初始化时通过 `binding.Validator.Engine().(*validator.Validate)` 注册 `RegisterTagNameFunc`，使校验失败时自动提取结构体字段的 `json` / `form` / `uri` 标签名（全 `snake_case`，而非 Go 大写字段名）。
2. **声明式参数绑定与字段错误自动翻译**：
   - Handler 层仅做薄适配：调用 `c.ShouldBindUri(&uriReq)`、`c.ShouldBindQuery(&queryReq)`、`c.ShouldBindJSON(&bodyReq)` 完成绑定与校验，再调用 `internal/service/*` 用例，将领域结果/领域错误映射为 HTTP 状态码与 `snake_case` DTO；
   - 若校验失败返回 `validator.ValidationErrors`，由 `ginx.BindError(c, err)` 统一转换为 `HTTP 400`、`code = "validation_failed"`，并将每项 `FieldError` 填入 `errors: [{field, code, message}]`；若为语法级 `*json.SyntaxError` 或类型不匹配，同样归一为 `400 validation_failed`。
3. **路由分组与权限守卫中间件**：
   - Admin 路由：`public := r.Group("/v1/admin/auth")`（挂载 `login`、`refresh`），`authed := r.Group("/v1/admin", AdminAuthMiddleware())`；管理员写路由（`POST /admins`、`PATCH /admins/:id`）额外挂载 `RequireSuperAdmin()` 中间件；
   - Console 路由：`public := r.Group("/v1/console/auth")`，`authed := r.Group("/v1/console", UserAuthMiddleware())`；针对 `/workspaces/:workspace_id/*` 子路由挂载 `WorkspaceRoleGuard(minRole)` 中间件。

### 1.2 请求追踪、统一响应信封与统一分页结构（全 `snake_case`）

- **Request ID**：所有 HTTP 请求由入口中间件读取 `X-Request-Id` 请求头（合法非空且长度 `<= 128` 时沿用，否则生成全新 `UUIDv7`），写入响应头 `X-Request-Id` 及响应体 `request_id` 字段，并注入 `context.Context` 供 `slog` 日志输出。
- **统一 JSON 信封（`APIEnvelope[T]`）**：Admin 与 Console **所有接口**（含登出、删除等无返回体操作，统一返回 `code: "ok", data: null`）均使用如下 `snake_case` JSON 结构：
  ```json
  {
    "code": "ok",
    "message": "ok",
    "data": { ... },
    "errors": [],
    "request_id": "0195f3e0-7c4a-7000-8000-1a2b3c4d5e6f"
  }
  ```
- **统一免 `COUNT(*)` 分页响应结构（`PageResult[T]`）**：PostgreSQL 列表与 ClickHouse 日志检索完全统一为同一分页契约：
  ```json
  {
    "items": [ ... ],
    "limit": 50,
    "offset": 0,
    "has_more": true
  }
  ```
  默认 `limit = 50`，最大 `limit = 200`，`offset >= 0`。所有分页查询统一向底层多取 1 行（`LIMIT limit + 1 OFFSET offset`），若结果长度 `> limit` 则截断至 `limit` 并置 `has_more = true`，彻底消除大表 `COUNT(*)` 开销。

### 1.3 标准错误码与 HTTP 状态码映射表

| 错误码 (`code`) | HTTP 状态码 | 触发场景 |
|---|---:|---|
| `ok` | `200` / `201` | 请求成功 |
| `validation_failed` | `400` | JSON 格式非法、必填字段缺失、枚举值不合法、参数越界（附带 `errors: [{field, code, message}]`） |
| `unauthenticated` | `401` | 缺少 Bearer Token、Token 过期/已吊销、密码或二步验证码错误、账号锁定或非 `active` |
| `forbidden` | `403` | 非工作区成员、角色权限不足（如普通 `admin` 修改管理员、`member` 创建 API Key 或工作区 `admin` 修改 `owner`） |
| `not_found` | `404` | 目标资源不存在（或归档元数据已按生命周期物理过期） |
| `conflict` | `409` | 唯一约束冲突（如邮箱、`slug`、供应商名称、路由对已存在，或 TOTP 已启用时重复初始化） |
| `unprocessable_entity` | `422` | 业务不变量冲突（如移除/降级最后一名 `owner` 或最后一名活跃 `super_admin`、互斥过滤参数同时传入） |
| `second_factor_required` | `428` | 登录密码校验通过且账号已启用 TOTP，但请求未携带 `totp_code` 或 `recovery_code` |
| `service_unavailable` | `503` | ClickHouse / RustFS / Redis 不可用，或未配置 `HYPERLLM_CREDENTIAL_KEY` |
| `internal_error` | `500` | 未预期的内部错误（客户端仅返回脱敏提示与 `request_id`，详细堆栈写入服务端错误日志） |

### 1.4 金额与时间序列化约定

- 所有金额字段（余额、单价、请求费用、调账金额）在 JSON 中**一律使用十进制字符串**（如 `"12.50000000"` 或 `"0.10050000"`），严禁使用 JSON Number 以防前端 IEEE-754 双精度浮点丢失精度。
- 所有时间字段一律使用 **RFC 3339 / ISO 8601 UTC 字符串**（如 `"2026-12-30T04:00:00Z"`）。

---

## 2. Admin 运营控制面全量接口规范（63 个接口，端口 `:8081`，前缀 `/v1/admin`）

除 `/v1/admin/auth/login` 与 `/v1/admin/auth/refresh` 外，其余所有接口必须携带 `Authorization: Bearer <admin_access_token>`。所有请求体、响应体、Query 与路径参数均为 `snake_case`。

### 2.1 认证与个人安全（7 个接口）

| 方法 | 路径 | 请求体 / 参数 | 响应 `data` | 核心实现要求 |
|---|---|---|---|---|
| `POST` | `/auth/login` | `{email, password, totp_code?, recovery_code?}` | `TokenResponse` | 按二步状态机校验，需二步时返回 `428` |
| `POST` | `/auth/refresh` | `{refresh_token}` | `TokenResponse` | 原子轮换 `admin_session` |
| `POST` | `/auth/logout` | 无 | `null` | 按当前 Access Token 哈希置 `revoked_at = now()` |
| `POST` | `/auth/totp/setup` | 无 | `{secret, otpauth_uri}` | 已启用报 `409`；AES-GCM 加密写入 `totp_enabled=false` |
| `POST` | `/auth/totp/confirm` | `{code}` | `{codes: string[]}` | 校验 6 位码后置 `totp_enabled=true`，生成并保存 10 个恢复码哈希 |
| `POST` | `/auth/recovery-codes` | 无 | `{codes: string[]}` | 仅 `totp_enabled=true` 可调用，覆盖重新生成 10 个恢复码 |
| `GET` | `/admins/me` | 无 | `AdminAccount` | 返回当前管理员信息及 `totp_enabled` 布尔值 |

### 2.2 管理员与用户账号管理（8 个接口）

| 方法 | 路径 | 请求体 / 参数 | 响应 `data` | 核心实现要求 |
|---|---|---|---|---|
| `GET` | `/admins` | `?limit&offset` | `PageResult<AdminAccount>` | 批量关联查询 `totp_enabled` 状态 |
| `POST` | `/admins` | `{email, display_name?, role?, password}` | `AdminAccount` | **限 `super_admin`**；事务创建 `admin_account` + `admin_credential` + 审计日志 |
| `GET` | `/admins/:id` | 路径 `id` | `AdminAccount` | 不存在报 `404` |
| `PATCH` | `/admins/:id` | `{email?, display_name?, role?, status?}` | `AdminAccount` | **限 `super_admin`**；保护最后一名活跃 `super_admin`（违例报 `422`）；停用时同步吊销活跃会话 + 审计日志 |
| `GET` | `/users` | `?limit&offset` | `PageResult<UserAccount>` | 分页列出租户用户账号 |
| `POST` | `/users` | `{email, display_name?, password}` | `UserAccount` | 事务创建 `user_account` + `user_credential` + 审计日志 |
| `GET` | `/users/:id` | 路径 `id` | `UserAccount` | 不存在报 `404` |
| `PATCH` | `/users/:id` | `{email?, display_name?, status?}` | `UserAccount` | 若停用同步吊销其 `user_session` + 审计日志 |

### 2.3 工作区、成员、项目与 API Key 管理（15 个接口）

| 方法 | 路径 | 请求体 / 参数 | 响应 `data` | 核心实现要求 |
|---|---|---|---|---|
| `GET` | `/workspaces` | `?limit&offset` | `PageResult<Workspace>` | 分页返回工作区（含 `zdr_enabled`） |
| `GET` | `/workspaces/by-user/:user_id` | 路径 `user_id` | `Workspace[]` | 返回指定用户所属的全部工作区 |
| `POST` | `/workspaces` | `{name, slug, owner_user_id?, zdr_enabled?}` | `Workspace` | 若传 `owner_user_id` 则同事务写入 `role='owner'` 成员 + 审计日志 |
| `GET` | `/workspaces/:id` | 路径 `id` | `Workspace` | 详情查询 |
| `PATCH` | `/workspaces/:id` | `{name?, slug?, status?, zdr_enabled?}` | `Workspace` | 状态或 `zdr_enabled` 变更时**批量失效该工作区 Redis API Key 缓存** + 审计日志 |
| `GET` | `/workspaces/:id/members` | 路径 `id` | `WorkspaceMember[]` | 列出工作区全体成员及角色 |
| `POST` | `/workspaces/:id/members` | `{user_id, role}` | `WorkspaceMember` | 重复添加报 `409` + 审计日志 |
| `PATCH` | `/workspaces/:id/members/:user_id` | `{role}` | `WorkspaceMember` | 强制执行「至少保留 1 名 `owner`」校验（违例报 `422`）+ 审计日志 |
| `DELETE` | `/workspaces/:id/members/:user_id` | 路径参数 | `null` | 强制执行「至少保留 1 名 `owner`」校验 + 审计日志 |
| `GET` | `/workspaces/:id/projects` | 路径 `id` | `Project[]` | 列出工作区下全部项目 |
| `POST` | `/workspaces/:id/projects` | `{name, slug}` | `Project` | 同工作区内 `slug` 唯一 + 审计日志 |
| `GET` | `/projects/:id` | 路径 `id` | `Project` | 项目详情 |
| `PATCH` | `/projects/:id` | `{name?, slug?, status?}` | `Project` | 若归档（`archived`），批量失效该项目下 API Key 缓存 + 审计日志 |
| `GET` | `/projects/:id/api-keys` | 路径 `id` | `APIKey[]` | 查看项目下全部 API Key 元数据（含 `key_prefix`，绝不返回明文或 `key_hash`） |
| `POST` | `/api-keys/:id/revoke` | 路径 `id` | `APIKey` | 运营侧强制吊销 API Key，立即 `DEL` 对应 Redis 鉴权缓存 + 审计日志（`action="revoke"`） |

### 2.4 供应商、上游模型、目录与路由管理（22 个接口）

以下所有写操作在提交 PG 事务后，**必须向 Redis Pub/Sub `hyperllm:{env}:config:reload` 发布一次热更新信号**，触发在线 `gateway` 实例秒级刷新内存快照：

| 方法 | 路径 | 请求体 / 参数 | 核心实现要求 |
|---|---|---|---|
| `GET` | `/providers` | `?limit&offset` | 分页返回 `Provider`（仅含 `has_credential: bool`，严禁返回密文或明文） |
| `POST` | `/providers` | `{name, base_url, credential?}` | `base_url` 去除尾部 `/`，无路径或根路径 `/` 时自动规范化追加 `/v1`；有 `credential` 则 AES-GCM 加密入库 |
| `GET` | `/providers/:id` | 路径 `id` | 供应商详情 |
| `PATCH` | `/providers/:id` | `{name?, base_url?, status?}` | 更新基础属性与状态（`base_url` 同样执行规范化）+ 审计日志 |
| `PUT` | `/providers/:id/credential` | `{credential}` | 旋转供应商密钥，审计动作记为 `"rotate"` |
| `DELETE` | `/providers/:id/credential` | 路径 `id` | 清空密钥列，审计动作记为 `"delete"` |
| `GET` | `/providers/:id/models` | 路径 `id` | 列出该供应商下的 `ProviderModel[]` |
| `POST` | `/providers/:id/models` | `{upstream_model, protocol, capabilities?}` | 校验 `protocol` 三选一及三元组唯一约束 |
| `GET` | `/provider-models/:id` | 路径 `id` | 上游模型详情 |
| `PATCH` | `/provider-models/:id` | `{upstream_model?, protocol?, capabilities?, status?}` | 更新上游模型属性与能力 JSON |
| `GET` | `/model-groups` | `?limit&offset` | 分页列出 `ModelGroup`（含 `routing_strategy`） |
| `POST` | `/model-groups` | `{name, description?, routing_strategy?}` | 默认策略 `priority_weighted` |
| `GET` | `/model-groups/:id` | 路径 `id` | 模型组详情 |
| `PATCH` | `/model-groups/:id` | `{name?, description?, routing_strategy?, status?}` | 更新模型组与路由策略 |
| `GET` | `/model-groups/:id/downstream-models` | 路径 `id` | 列出组内全部对外模型 `DownstreamModel[]` |
| `POST` | `/model-groups/:id/downstream-models` | `{name, display_name?, capabilities?}` | `name` 全局唯一 |
| `GET` | `/downstream-models/:id` | 路径 `id` | 对外模型详情 |
| `PATCH` | `/downstream-models/:id` | `{name?, display_name?, capabilities?, status?}` | 更新对外模型属性与状态 |
| `GET` | `/downstream-models/:id/routes` | 路径 `id` | 列出绑定至该对外模型的 `Route[]` |
| `POST` | `/downstream-models/:id/routes` | `{provider_model_id, priority, weight, max_concurrency?}` | `weight >= 0`，`max_concurrency > 0`（或 `null` 不限流） |
| `GET` | `/routes/:id` | 路径 `id` | 路由详情 |
| `PATCH` | `/routes/:id` | `{priority?, weight?, max_concurrency?, status?}` | 支持动态改权重、优先级、并发上限与启停状态 |

### 2.5 价格版本、钱包管理与调账、请求日志原文抽查与审计（11 个接口）

| 方法 | 路径 | 请求体 / 参数 | 核心实现要求 |
|---|---|---|---|
| `GET` | `/price-versions` | `?scope=downstream\|provider&target_id=<uuid>` | 按 `effective_at DESC` 列出目标模型的全部历史与待生效价格版本 |
| `POST` | `/price-versions` | `{scope, downstream_model_id?, provider_model_id?, currency, input_per_million, output_per_million, cache_read_per_million, cache_write_per_million, effective_at}` | 严格校验 `scope` 与目标 ID 互斥；创建后向 Redis Pub/Sub 广播配置热更新信号 |
| `GET` | `/price-versions/:id` | 路径 `id` | 单条价格版本详情 |
| `GET` | `/workspaces/:workspace_id/wallet` | 路径 `workspace_id` | **优先读取 Redis 实时可用余额**，Redis 键不存在或异常时回退 PG `wallet.balance` |
| `POST` | `/workspaces/:workspace_id/wallet` | `{currency}` | 校验 3 位大写 ISO 货币码，初始余额 `0` |
| `PATCH` | `/workspaces/:workspace_id/wallet` | `{status}` | 修改钱包状态（`active`/`suspended`/`closed`），提交后**批量失效该工作区 Redis API Key 缓存** + 审计日志 |
| `GET` | `/workspaces/:workspace_id/wallet/adjustments` | `?limit&offset` | 分页返回 `PageResult<WalletAdjustment>` 调账流水（按 `created_at DESC`） |
| `POST` | `/workspaces/:workspace_id/wallet/adjustments` | `{direction: "credit"\|"debit", amount, idempotency_key?, reason?}` | 校验 `amount > 0`；**先提交 PG 事务**（增减 `wallet.balance` + 写 `wallet_adjustment` 流水 + 写 `adjust` 审计日志），提交后再调用 `wallet_adjust.lua` 同步更新 Redis（3 次重试失败则尝试 `DEL` 余额键校准并告警） |
| `GET` | `/workspaces/:workspace_id/request-logs` | `?from&to&model&outcome&project_id&limit&offset` | 查 ClickHouse，返回 `PageResult<AdminRequestLog>`，每项附带 `has_archive: archive_key != "" && archive_length > 0` |
| `GET` | `/workspaces/:workspace_id/request-logs/:request_id/payload` | 路径参数 | 先从 ClickHouse 查双指针，再向 RustFS 发起 1~2 次 HTTP `Range` 请求并 Zstd 解压切片合并（ZDR 响应后置风控过期场景返回 `request_body: null, request_body_expired: true`），**强制写入 `action='view_payload'` 审计日志**后返回 `RequestPayload` |
| `GET` | `/audit-logs` | `?workspace_id` 或 `?actor_type&actor_id` + `&limit&offset` | 两组过滤条件同时传入时返回 `422`；按 `created_at DESC` 分页 |

---

## 3. Console 租户控制面全量接口规范（27 个接口，端口 `:8082`，前缀 `/v1/console`）

除 `/v1/console/auth/login` 与 `/v1/console/auth/refresh` 外，其余接口必须携带 `Authorization: Bearer <user_access_token>`。所有请求体、响应体、Query 与路径参数均为 `snake_case`。

| 分类 | 方法与路径 | 最低角色要求 | 核心实现要求 |
|---|---|---|---|
| **认证 (6)** | `POST /auth/{login,refresh,logout,totp/setup,totp/confirm,recovery-codes}` | 已登录（login/refresh 匿名） | 共用 `internal/service/auth`，操作 `user_*` 表，字段与 Admin 完全对称 |
| **个人 (2)** | `GET /me`、`PATCH /me` (`{display_name}`) | 已登录用户 | 返回含 `totp_enabled` 的当前用户资料；支持修改显示名称并记审计日志 |
| **工作区 (4)** | `GET /workspaces`、`POST /workspaces` (`{name, slug}`)、`GET /workspaces/:id`、`PATCH /workspaces/:id` (`{name?, slug?}`) | `GET`: `member`<br/>`PATCH`: `admin`/`owner` | `POST` 在同事务内创建工作区并将当前用户设为 `owner`；`PATCH` 不可修改 `zdr_enabled` 或 `status` |
| **成员 (4)** | `GET /workspaces/:id/members`、`POST /workspaces/:id/members` (`{email? \| user_id?, role}`)、`PATCH .../members/:user_id` (`{role}`)、`DELETE .../members/:user_id` | `GET`: `member`<br/>写: `admin`/`owner` (`owner` 变更限 `owner`) | 成员列表返回关联的 `email` 与 `display_name`；邀请成员支持直接传已注册用户邮箱；严格保护最后一名 `owner` |
| **项目 (4)** | `GET /workspaces/:id/projects`、`POST /workspaces/:id/projects` (`{name, slug}`)、`GET /projects/:id`、`PATCH /projects/:id` (`{name?, slug?, status?}`) | `GET`: `member`<br/>写: `admin`/`owner` | 校验项目所属工作区成员身份；归档项目时同步失效其下 API Key 缓存 |
| **API Key (3)** | `GET /projects/:id/api-keys`、`POST /projects/:id/api-keys` (`{name, expires_at?}`)、`POST /api-keys/:id/revoke` | `admin` / `owner`（`member` 禁访） | `POST` 创建响应返回 `{key: APIKey, plaintext: "sk-..."}`（唯一一次明文展示）；**`revoke` 幂等置 `revoked` 并立即 `DEL` Redis 鉴权缓存** |
| **钱包 (1)** | `GET /workspaces/:workspace_id/wallet` | `member` | 优先读 Redis 实时可用余额，冷缓存回退 PG；未开通钱包返回 `404` |
| **模型目录 (2)** | `GET /models`、`GET /models/:name` | 已登录用户 | 仅返回 `status='active'` 且所属 `ModelGroup` 为 `active` 的对外模型（含 `model_group` 名称与 `capabilities`） |
| **请求日志 (1)** | `GET /workspaces/:workspace_id/request-logs` | `member` | 查 ClickHouse 指标、Token、费用与 `zdr`/`retention_tier` 标记，返回 `PageResult<ConsoleRequestLog>`；响应 DTO **剔除上游渠道隐私字段（`provider_id`、`provider_model`、`wallet_id`）且编译期无任何归档原文依赖** |

---

## 4. 双管理前端实现规范（`frontend/shared`、`frontend/admin` & `frontend/console`）

### 4.1 技术栈与状态管理原则

- **工程结构与核心依赖**：`pnpm` Workspace 单仓管理 `@hyperllm/shared`（`frontend/shared`）、`@hyperllm/admin`（`frontend/admin`，Vite `:5173` `/api -> :8081/v1/admin`）与 `@hyperllm/console`（`frontend/console`，Vite `:5174` `/api -> :8082/v1/console`）；技术栈为 React 19 + TypeScript + Vite 8 + Tailwind CSS v4 + `@base-ui/react`（shadcn 风格无障碍原语）+ `react-router` v8 + `@tanstack/react-query` v5 + `zod` + `lucide-react` + `sonner`。
- **Apple HIG 视觉与零 FOUC 主题**：采用无边框亮度层级（`--bg-grouped` / `--bg-sidebar` / `--bg-cell` / `--bg-elevated`）、仅悬浮工具栏滚动吸附与 `⌘K` 命令面板使用 `.apple-glass`、原生 `light-dark()` + `<meta name="color-scheme">` + 同步 `theme-init.js`、以及 `contrast.mjs` WCAG `>= 4.5:1` 校验。
- **API 契约对齐**：前端 API 类型与请求/响应解析直接遵循后端 `snake_case` 字段（如 `request_id`、`access_token`、`refresh_token`、`totp_code`、`recovery_code`、`has_more`）。
- **无外部全局状态库**：服务端资源缓存统一归 TanStack Query 管理，列表筛选优先通过 `useUrlFilters` 与 URL 查询参数同步；Access Token 仅保存在模块内存变量，Refresh Token 保存在独立 `localStorage` 键（`hyperllm.admin.refresh_token` / `hyperllm.console.refresh_token`）。
- **单飞 401 刷新拦截器（`frontend/shared/src/lib/api-client.ts`）**：
  - 页面首次加载时若内存无 Access Token 但存在 Refresh Token，先阻塞完成一次 `POST /auth/refresh` 再挂载受保护路由（展示 `AuthSplash`）；
  - 并发业务请求收到 `401` 时，共享同一个 `refreshPromise: Promise<TokenResponseDTO> | null` 单飞刷新一次并自动重放原请求；若刷新失败则清空 `localStorage` 并跳转 `/login`。
- **428 二步验证交互**：登录表单提交收到 `HTTP 428`（`code === "second_factor_required"`）时，密码仅保留在当前组件内存中，界面切换至 6 位 TOTP 输入框（附「无法使用验证器？使用恢复码」切换入口），携带 `totp_code` 或 `recovery_code` 再次提交至同一登录接口。
- **展示格式化硬约束**：
  - 时间统一格式化为带本地时区偏移的绝对时间 `YYYY-MM-DD HH:mm:ss ±HH:MM`（`frontend/shared/src/lib/datetime.ts`）；
  - 金额通过十进制字符串解析（`frontend/shared/src/lib/money.ts`，严禁经过 `float64`），支持 $10^{-8}$ 精度，表格右对齐并启用 `tabular-nums` 等宽数字排版；
  - 全部列表须完备覆盖 **Skeleton 加载态**、**带 `request_id` 与重试按钮的错误态**、以及**带下一步引导动作的空状态**；Console 编译期与静态代码完全禁止引入任何 `/payload` 或 `archive` 引用。

---

## 5. 高性能压测体系实现规范（`benchmark/`）

### 5.1 模拟上游服务器（`benchmark/cmd/upstream`）

为在单机隔离压测中支撑 `>= 5,000` 并发流（每秒发出 `>= 200,000` 个 SSE 帧）且自身不抢占过多 CPU：
- **零反射快速请求校验（`json_fast.go`）**：仅用字节扫描提取请求中的 `"model"` 与 `"stream"` 字段，跳过全量 JSON 反序列化；
- **多 Shard 定时器引擎 + Linux `io_uring` 批量发帧（`iouring_linux.go` / `engine_linux.go`）**：
  - 连接按轮询分配至 `N` 个独立 Shard，每个 Shard 绑定单个 OS 线程（`runtime.LockOSThread()`）；
  - 在 Linux 内核 `>= 5.10` 下直接通过系统调用 `io_uring_setup`（开启 `COOP_TASKRUN | SINGLE_ISSUER | DEFER_TASKRUN`）初始化环形队列，每个发帧周期将当前 Shard 内所有到期连接的 `IORING_OP_SEND` SQE 一次性填入提交环，**仅用单次 `io_uring_enter` 系统调用完成跨数百个 Socket 的批量非阻塞写出**；
  - 非 Linux 平台或内核受限时（`iouring_other.go`）自动平滑回退标准 `net.Conn.Write`；
  - 流结束帧附带精确等于配置 `-input-tokens` 与 `-output-tokens` 的协议标准 `usage` JSON，以驱动网关真实结算路径。

### 5.2 压测负载客户端（`benchmark/cmd/load`）与 4C8G 验收流程

- **无锁对数直方图**：使用 `[32 * 64]atomic.Int64` 对数子桶直方图无锁统计 `response_headers`、`first_content`（TTFT）、`frame_gap` 与单流 `decode_tps` 的 `p01 / p05 / p50 / p95 / p99`。
- **分阶段压测控制**：严格区分 `ramp`（线性爬坡）$\rightarrow$ `warmup`（预热，不计入正式统计）$\rightarrow$ `duration`（正式采样窗口，重置直方图）$\rightarrow$ `drain`（等待在途流正常收尾）。
- **4C8G 资源硬隔离剖析方法**：
  1. 在 Linux 压测机上使用 `systemd-run --scope -p CPUQuota=400% -p MemoryMax=8G -p MemorySwapMax=0 -- taskset -c 0-3` 启动 `gateway` 二进制（设 `GOMAXPROCS=4`、`GOMEMLIMIT=6800MiB`）；
  2. 将 5 个中间件容器、`worker`、`upstream` 与 `load` 全部通过 `cpuset` / `taskset` 绑定到非网关核心（如 `4-15`），归档暂存目录与计费 WAL 目录指向真实 NVMe 磁盘（严禁落入 `/tmp` `tmpfs`）；
  3. 稳态采样窗口内通过 Go 原生 `net/http/pprof` 采集 30 秒 CPU Profile、Alloc/Inuse Heap Profile、Goroutine 与 Mutex Profile，核验热路径零意外堆逃逸与锁竞争。
