# hyperllm-persistence

jOOQ 持久化适配器。表与 record 类由真实 PostgreSQL schema 生成，生成结果提交在
`src/main/java/app/maltese/hyperllm/persistence/jooq`。

## 重新生成

先启动本地 PostgreSQL，并确保 Flyway V1 已执行：

```bash
docker compose up -d postgres
# 通过 admin/console/worker 启动执行 Flyway，或手工执行 V1__init.sql
./mvnw -Pjooq-codegen -pl persistence generate-sources
```

默认连接 `jdbc:postgresql://localhost:5432/hyperllm`，用户名和密码都是
`hyperllm`。可通过 `-Djooq.codegen.url=...`、`-Djooq.codegen.user=...`、
`-Djooq.codegen.password=...` 覆盖。

不使用 `DDLDatabase`：V1 使用 `jsonb`、`inet` 和 `uuidv7()`，需要从真实
PostgreSQL 反向工程。

## 边界

- `domain` 不依赖本模块。
- `admin`、`console`、`worker` 使用完整 repository。
- `gateway` 目前也依赖本模块，但只允许使用 `LedgerRepository`；阻塞调用必须放在
  专用有界 executor 上。
