# 0005. 租户边界、ID 与迁移归属

- Status: Accepted
- Date: 2026-10-14

## Context

系统需要同时支持：一个用户账户（user account）属于多个 Workspace，一个 Workspace 有多个用户账户（成员），一个 Workspace 有多个 Project。管理员（admin）是平台侧身份，不和用户账户共用同一张表。API Key、用量、钱包、账本和审计都必须落在明确的租户边界内。

数据面默认不访问 PostgreSQL；记账早期的唯一例外是 gateway 向 `ledger` 表追加记录（见 `0006`、`0009`）。控制面和 worker 需要共享同一套 schema 与迁移历史，多模块同时启动时，迁移必须只有一个事实来源。

## Decision

1. `UserAccount`、`AdminAccount`、`Workspace`、`Project` 是独立实体：
   - `admin_account` 是平台管理员身份，不参与 Workspace 成员关系；
   - `workspace_member` 关联 UserAccount 与 Workspace，并保存角色；
   - Project 属于 Workspace；
   - API Key 属于 Project；
   - 请求按 API Key → Project → Workspace 解析租户。
2. 所有租户拥有的数据行必须带 `workspace_id`；跨 Workspace 的外键和查询必须被拒绝。平台管理员绕过租户隔离时必须走显式管理接口并写审计。
3. 主键使用 UUIDv7；对外 ID 不暴露数据库顺序信息。`ledger`、`audit_log` 也用 UUIDv7 主键，`ledger` 另保留 `seq bigserial` 仅用于 worker 顺序消费。时间字段统一使用 `timestamptz`。
4. 数据库迁移集中在一个只放资源的 `backend/migrations` 模块：
   - `admin`、`console`、`worker` 依赖该模块；
   - `gateway` 不依赖该模块；
   - Flyway 版本化迁移 forward-only，禁止修改已发布的迁移文件；
   - 多个 deployable 可以同时启动并依赖 Flyway 锁串行迁移；
   - 破坏性变更使用 expand/contract，不在同一发布中删列。
5. 访问控制同时存在于 API 层和查询层；不能只靠前端隐藏。

## Consequences

- 租户列和组合索引会增加存储与写入成本，但能让越权查询在 SQL 层暴露。
- 迁移模块增加一个构件，但避免 SQL 进入 gateway classpath。
- 所有跨 Workspace 的关联都必须显式建模，不能依赖隐式全局 ID。
- 生产迁移需要按 expand/contract 分多次发布，发布流程更慢但可回滚。

## Alternatives

- **按账户分库**：当前规模和运维复杂度不支持，拒绝。
- **把迁移放在 `domain` 模块**：gateway 依赖 domain，会把迁移资源带入数据面，拒绝。
- **每个 deployable 各自维护迁移**：会产生版本冲突和重复 schema，拒绝。
- **使用数据库自增 ID 作为对外 ID**：泄露规模且不利于异步链路，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0004-adapter-capability-versioning.md`
