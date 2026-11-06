# Admin 前端

适用于 `frontend/admin`。硬性视觉与交互约束见 `frontend-guidelines.md`，本文件只规定应用架构、路由和接口约定。

## 1. 技术栈

| 用途 | 依赖 | 版本 |
|---|---|---|
| 路由 | `react-router` | 8.5.4 |
| 服务端状态 | `@tanstack/react-query` | 5.108.7 |
| 表单 | `react-hook-form` | 7.93.0 |
| 校验 | `zod` + `@hookform/resolvers` | 4.6.7 / 7.0.14 |
| 组件 | shadcn/ui Base UI preset `b27GcrRo` | 现有 |

- 只使用 shadcn/ui 和 Animate UI 提供的组件。
- 表单统一使用 shadcn `Field` + RHF + zod，不使用 placeholder 代替 label。
- 不使用图表库：后端没有聚合指标接口。
- 不引入全局状态库；服务端状态归 React Query，界面状态留在组件内。

## 2. 路由

```text
/login
/account
/workspaces
/workspaces/:workspaceId
/users
/admins
/providers
/providers/:providerId
/provider-models/:providerModelId
/catalog/model-groups
/catalog/model-groups/:groupId
/catalog/downstream-models/:modelId
/audit-logs
/                     -> /workspaces
*                     -> 404
```

- 工作区详情的成员、项目、钱包使用 Tabs。
- 模型组、下游模型、路由使用页面层级 + 面包屑，不放入侧栏多级导航。

## 3. 接口约定

- 浏览器请求统一以 `/api` 为前缀，Vite 开发代理 rewrite 到 `http://localhost:8081`。
- 生产部署需要把 `/api` 反向代理到 admin 后端，并去掉 `/api` 前缀。
- 响应统一为 `ApiResponse<T>`，成功时取 `data`；失败时使用 `code`、`message`、`errors`、`requestId`。
- 分页列表返回 `PageResult<T>`，`total` 可能为 null。后续分页为空时保留“上一页”，使用当前页为空的提示，支持返回已有记录。
- 钱包账本使用 `after_seq` 游标。新增调账后重新验证已加载账本分页，保留历史记录的连续加载顺序。
- 审计日志使用 `workspace_id` 或 `actor_type` + `actor_id`，两组过滤互斥。
- 价格版本必须按 `scope` + `target_id` 查询，不提供全局价格列表。
- 新建路由时先选择供应商，再加载该供应商的模型。供应商和模型查询各自显示加载状态、错误原因及重试入口，编辑路由按模型 ID 查询显示名称。
- 创建供应商或工作区成功后进入相应详情页，继续配置。
- 用户列表可通过 `GET /v1/admin/workspaces/by-user/{userId}` 查看所属工作区。用户和工作区列表搜索加载全部分页后在本地过滤。
- 成员角色通过确认表单保存。价格区分对外价格和供应商成本，每次打开创建表单时使用当前本地时间。
- 供应商凭据只写不读，页面只展示 `hasCredential`。

## 4. 认证与会话

- 登录分两步。第一步只输入邮箱和密码；账号启用两步验证时进入验证码页，恢复码通过“无法使用验证器”入口使用。
- `POST /v1/admin/auth/login` 保留邮箱、密码和可选 `totpCode` / `recoveryCode` 请求。密码正确且账号启用两步验证、请求未提供验证码时，返回 HTTP 428、`code=second_factor_required`，不创建会话、不增加失败次数。
- 验证码页向同一接口再次提交邮箱、密码及一种验证码。错误密码或错误验证码继续使用原有失败计数和锁定逻辑。账号密码仅保留在当前表单内存，返回第一步清除验证码。
- 两步验证绑定时在浏览器本地生成二维码，扫码后输入验证码确认启用。手动添加入口提供密钥和 otpauth URI，二维码生成失败时仍可使用。关闭绑定页面后清理本次密钥和验证码。
- 重新生成恢复码失败时保持确认框打开，显示错误原因和 requestId，支持直接重试。每次重新打开确认框清除上次错误。
- Access token 只保存在内存；refresh token 保存在 `localStorage`。
- 页面刷新时用 refresh token 换取新的 access token。
- 请求返回 401 时单飞刷新一次，刷新失败清空会话并回到登录页。
- 退出登录调用后端接口后清空本地会话。

## 5. 展示约定

- 时间使用绝对时间并带时区偏移：`YYYY-MM-DD HH:mm:ss +08:00`。
- 金额使用后端 decimal 字符串，最多 8 位小数，去掉尾零，最少 2 位，`tabular-nums` 右对齐。
- token 数使用千分位。
- 状态使用文字 Badge，不只依赖颜色。
- UUID 在列表中缩短显示，详情页显示完整值并提供复制。

状态文案：

```text
active 启用 / suspended 已暂停 / closed 已关闭
disabled 已禁用 / archived 已归档
```

## 6. 空、错、加载

- 空状态必须包含下一步动作。
- 错误必须包含原因、requestId、重试或返回动作。
- 加载使用 Skeleton 表格行。
- 成功反馈只在结果不可见时使用 toast。

## 7. 已知限制

- 资源选择器按后端分页加载完整候选集，按 ID 去重，支持按名称、邮箱或 ID 在本地搜索。用户、管理员、工作区、供应商及供应商模型均使用可搜索的选择框，枚举字段保留固定选项。加载失败时显示原因、requestId 和重试入口，取消查询会中止后续分页。候选集很大时首次加载仍需等待全部分页完成。
- 钱包调整会在 PostgreSQL 事务内原子增减 `wallet.balance`、记录审计日志，并同步通过幂等 Lua 脚本更新 Redis 实时可用余额（Redis 不可用时回滚 PG 事务）；钱包余额查询优先展示 Redis 实时可用余额，冷缓存时回退 PostgreSQL。
- Access token 内存保存、refresh token 存 `localStorage`，存在 XSS 风险；改为 httpOnly cookie 需要后端调整登录响应。
- 多标签页同时刷新可能出现 refresh token 轮换竞争。

## 8. 验证

```bash
cd frontend/admin
pnpm lint
pnpm build
node --test tests/pagination-helper.test.ts
pnpm test
```

浏览器回归测试使用 Playwright，通过拦截 API 覆盖正常入口和失败恢复路径。首次执行前运行 `pnpm exec playwright install chromium`。

手工联调需要 PostgreSQL、Redis、Kafka、ClickHouse、RustFS、worker 和 admin 后端。请求结算由 gateway 直写 Kafka、worker 批量聚合扣减 PostgreSQL 钱包余额；请求日志由 gateway 异步写 Kafka（`hyperllm.usage.v1`）、worker 批量写 ClickHouse，并在工作区详情的「请求日志」标签页按任意时间范围筛选查看；请求与重构后的响应原文按工作区 `zdrEnabled` 策略经 gateway 本地落盘打包（默认 100 MB 或 30 秒）写入 RustFS（标准请求 90 天、ZDR 请求 7 天、风控命中 ZDR 预留 30 天），管理员可在「请求日志」抽屉中按 Byte-Range 单条查阅并强制写入 `view_payload` 审计日志；管理后台调账同步生效。
