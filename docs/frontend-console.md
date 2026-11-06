# Console 前端

页面规范见 `frontend-guidelines.md`。

## 认证

浏览器通过 `/api` 访问 console 后端，代理需移除此前缀。登录分为邮箱密码与按需二次验证两步。恢复码通过验证器不可用入口使用。密码正确且启用两步验证时，未提供验证码的登录请求返回 HTTP 428、`second_factor_required`，不创建会话，也不增加失败次数。

Access token 保存在内存，refresh token 保存在 localStorage，页面刷新后通过 refresh 接口恢复会话。

`GET /v1/console/me` 返回 `totpEnabled`，账户页提供扫码绑定、手动添加及恢复码管理。显示名称通过 `PATCH /v1/console/me` 修改。

## 工作区和项目

工作区列表、资料、成员、项目和钱包使用 `/v1/console/workspaces` 下的接口。所有者和管理员可以修改工作区、管理成员和项目。所有者角色只能由所有者授予或调整，工作区至少保留一名所有者。成员列表显示已有用户的邮箱和显示名称。添加成员可以提供用户邮箱，原有用户 ID 请求仍受支持。成员信息接口返回 `email` 和 `displayName`。

侧栏支持切换工作区，并直接进入项目、API 密钥、成员、钱包和请求日志。API 密钥页按项目选择密钥，项目详情也提供密钥管理。密钥列表和创建、撤销操作限工作区所有者或管理员。创建响应中的密钥明文仅在创建时展示，应立即保存。

钱包显示 Redis 实时可用余额（冷缓存时回退 PostgreSQL），尚未配置钱包时提示联系管理员。请求日志页使用 `/v1/console/workspaces/{workspaceId}/request-logs` 查询 ClickHouse 中的逐笔请求元数据、延迟（TTFT / 总耗时）、Token 用量、留档策略标记（标准 / ZDR）与费用，支持按任意时间范围、模型与结果状态筛选分页；Console 端不提供原文下载以保障 ZDR 隔离。金额以服务端返回的十进制字符串展示。模型目录和详情使用 `/v1/console/models`，展示模型名称、分组和能力。

## 本地开发和验证

在 `frontend/console` 目录运行 `pnpm install --frozen-lockfile` 和 `pnpm dev`。开发代理将 `/api` 转发到 `http://localhost:8082`，可通过 `VITE_API_BASE` 配置 API 前缀。运行 `pnpm lint`、`pnpm build` 和 `node --test tests/*.test.ts tests/*.test.mjs` 验证前端。后端认证相关测试可在 `backend` 运行 `./mvnw -q -pl console -am test`。
