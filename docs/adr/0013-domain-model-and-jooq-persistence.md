# 0013. Domain 模型与 jOOQ 持久化边界

- Status: Accepted
- Date: 2026-10-14

## Context

V1 迁移包含 16 张表，覆盖用户、管理员、Workspace、Project、API Key、Provider、模型目录、路由、价格、钱包、余额、账本和审计。管理员和终端用户是两类独立身份，分别存放在 `admin_account` 和 `user_account`，不能合并。

数据面只允许 gateway 为了记账访问 `ledger`；控制面、worker 和 gateway 需要共享同一套实体和持久化实现。早期不引入 JPA/Hibernate，因为这里大量使用 PostgreSQL 特性：`uuidv7()`、`jsonb`、`inet`、组合外键和 `numeric(20,8)`。

## Decision

1. `domain` 只包含纯 Java 模型、领域规则和 repository 端口：
   - 不依赖 Spring、jOOQ、Jackson、Redis、Kafka；
   - 实体使用不可变 record，构造时校验不变量；
   - `AdminAccount` 与 `UserAccount` 完全独立，状态枚举也不共用。
2. 新增 `persistence` 模块，使用 jOOQ 3.21.5：
   - jOOQ 版本由 Spring Boot 4.1.1 BOM 固定；
   - 通过 `jooq-codegen` profile 连接真实 PostgreSQL 生成表和 record 类；
   - 生成结果提交到仓库，常规构建不连接数据库；
   - 不使用 `DDLDatabase`，因为其 H2 后端无法可靠解析 `jsonb`、`inet` 和 `uuidv7()`。
3. gateway 目前也依赖 `persistence`，但只允许注入 `LedgerRepository`：
   - 不查询配置、账户或其他表；
   - jOOQ/JDBC 调用是阻塞的，必须放在专用有界 executor 上，不能进入 Reactor Netty event loop；
   - Hikari 只服务账本写入，配置懒连接。
4. 金额与状态：
   - `Money` 统一 scale 8，使用 `HALF_UP`；
   - `wallet_balance.balance` 允许为负；
   - 状态、角色、协议等字段使用 domain 枚举，未知 wire 值直接报错；
   - 数据库 text 列目前不额外加 CHECK，枚举约束由 domain 承担。
5. 持久化语义：
   - `LedgerRepository.append` 按 `request_id` 幂等，重复请求返回已有行；
   - `WalletRepository.applyLedger` 使用 `last_applied_ledger_seq < seq` 的条件 UPDATE；
   - `WalletRepository.insert` 同时创建余额行；
   - 事务边界在应用服务，repository 不自行开启业务事务。

## Consequences

- domain 可以被 gateway、admin、console、worker 安全复用，不把 SQL 依赖带入 domain。
- gateway 因依赖 persistence 会带入 jOOQ、spring-jdbc、Hikari 和 PostgreSQL 驱动；只能靠代码约束和后续 ArchUnit 测试限制其只使用 `LedgerRepository`。
- jOOQ 生成物需要随 schema 变化重新生成，生成命令依赖一个已执行 Flyway 的 PostgreSQL。
- `jsonb`、`inet` 和 domain 值对象之间需要显式转换，集成测试必须覆盖。
- 状态枚举比数据库更严格；未知值会在读取时失败，这是有意的 fail-fast。
- 早期 schema 仍保持简单，不引入分区、复式分录或独立 outbox。

## Alternatives

- **JPA/Hibernate**：组合主键、JSONB、批量条件 UPDATE 和显式 SQL 都不如 jOOQ 直接，拒绝。
- **Spring JDBC / JdbcClient**：可行，但 jOOQ 的表和字段类型更适合本项目大量手写映射，选择 jOOQ。
- **DDLDatabase 生成 jOOQ 代码**：H2 无法可靠解析 PostgreSQL 专用类型，拒绝。
- **gateway 不依赖 persistence**：需要再写一套 ledger 写入适配器，暂时接受 gateway 依赖 persistence。
- **管理员和用户共用账户表**：身份、权限和审计边界不同，拒绝。

## References

- `docs/adr/0005-tenancy-id-and-migrations.md`
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
- `docs/adr/0011-single-ledger-table-indexes.md`
- `docs/backend-todo.md` C/F/H 部分
