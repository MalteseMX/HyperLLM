# 存储架构与 Schema 实现指南

本文档规定 HyperLLM 所依赖的五类基础设施（**PostgreSQL 18+**、**Redis**、**Kafka**、**ClickHouse**、**RustFS / S3**）的数据模型、精确 DDL、`goose` 迁移、`sqlc` 代码生成、键空间命名、全 `snake_case` 消息事件契约与一致性约束。所有字段名、枚举值与约束条件不得擅自增删或改名。

---

## 1. 存储职责划分

| 存储组件 | 承载数据类型 | 一致性与持久化要求 |
|---|---|---|
| **PostgreSQL 18+** | 管理员/用户账号与会话、工作区/成员/项目/API Key、供应商/模型目录/路由、价格版本、钱包主账余额、调账流水、Kafka 结算消费水位、全量操作审计日志 | 强一致 ACID 事务；主键统一使用 PostgreSQL 18 内置 `uuidv7()` 保证时间有序与 B-Tree 局部性 |
| **Redis** | 数据面 API Key 鉴权缓存、工作区实时可用余额（$10^{-8}$ 整数单位）、请求预扣单（Hold）、管理端调账幂等锁、**唯一实时配置热更新 Pub/Sub 通道** | 开启 `appendonly yes`、`appendfsync everysec`、`maxmemory-policy noeviction`（严禁驱逐计费预扣键） |
| **Apache Kafka** | 网关结算事件流（`hyperllm.billing.v1`）、脱敏请求日志流（`hyperllm.usage.v1`） | Producer 开启 `acks=all`、幂等发送（`enable.idempotence=true`）与 `lz4` 压缩；Consumer 关闭自动提交，批处理成功后手动提交 Offset |
| **ClickHouse 25.8+** | 海量逐笔请求可观测元数据（协议、模型、路由、状态、TTFT、总耗时、4 维 Token、费用、留存标记、双归档指针） | `ReplacingMergeTree` 按月分区；仅供检索展示，不参与钱包余额扣减计算 |
| **RustFS (S3 兼容)** | 经微块 Zstd 压缩打包的 `.seg` 请求体与结构化响应原文段文件 | 写后不可变（Immutable Objects），由 S3 Bucket Lifecycle 按前缀自动物理过期清理 |

---

## 2. PostgreSQL 18+ 数据库实现规范（`goose` + `sqlc`）

### 2.1 `goose` 迁移执行机制

- **迁移目录与命名**：所有 SQL 迁移文件统一存放在 `backend/migrations/`，采用 `goose` 5 位递增编号命名（如 `00001_init.sql`），并通过 `backend/migrations/embed.go`（`//go:embed *.sql`）编译为 `embed.FS`；同时该目录直接作为 `backend/sqlc.yaml` 的唯一 Schema 输入源（`sqlc` 原生解析 `-- +goose Up` 段并忽略 `-- +goose Down` 段）。
- **迁移脚本规范**：每个迁移文件必须同时提供 `-- +goose Up` 与 `-- +goose Down` 段；包含多语句块或函数定义时使用 `-- +goose StatementBegin` / `-- +goose StatementEnd` 包裹。
- **并发安全执行器**：`backend/internal/infra/postgres/migrator/migrator.go` 基于 `github.com/pressly/goose/v3` 构造 `goose.Provider`，强制挂载 `lock.NewPostgresSessionLocker()`（使用 PostgreSQL 会话咨询锁串行保护），迁移版本记录在 goose 默认表 `goose_db_version`。
- **执行入口与运维边界**：
  - **生产与 CI 标准入口**：独立命令行 `backend/cmd/migrate`（支持 `up`、`status`、`down` 子命令），在服务滚动发布前以一次性 Job / InitContainer 执行；
  - **开发态可选自动迁移**：仅当显式配置 `HYPERLLM_AUTO_MIGRATE=true` 时，允许 `admin` / `console` / `worker` 启动阶段调用同一 `migrator.Up(ctx)` 幂等升级；
  - **`gateway` 永不执行 DDL**：`gateway` 进程不导入迁移器，仅建立只读连接池。
- **`updated_at` 维护约定**：所有含 `updated_at` 列的表不依赖隐式数据库触发器，统一在 `queries/*.sql` 的 `UPDATE` 语句中显式写 `updated_at = now()`。

### 2.2 完整基线 DDL（`backend/migrations/00001_init.sql`）

```sql
-- +goose Up
-- 依赖 PostgreSQL 18+ 原生 uuidv7()

-- ============================================================
-- 1. 账号、认证凭据与会话（Admin 与 User 物理分表隔离）
-- ============================================================
CREATE TABLE user_account (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    email        text NOT NULL UNIQUE,
    display_name text,
    status       text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended', 'closed')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_account (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    email        text NOT NULL UNIQUE,
    display_name text,
    role         text NOT NULL DEFAULT 'admin'
        CHECK (role IN ('super_admin', 'admin')),
    status       text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended', 'closed')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_credential (
    admin_account_id       uuid PRIMARY KEY REFERENCES admin_account(id) ON DELETE CASCADE,
    password_hash          text NOT NULL,
    totp_secret_ciphertext text,
    totp_key_version       text,
    totp_enabled           boolean NOT NULL DEFAULT false,
    recovery_codes         jsonb NOT NULL DEFAULT '[]'::jsonb,
    failed_attempts        integer NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    locked_until           timestamptz,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_credential (
    user_account_id        uuid PRIMARY KEY REFERENCES user_account(id) ON DELETE CASCADE,
    password_hash          text NOT NULL,
    totp_secret_ciphertext text,
    totp_key_version       text,
    totp_enabled           boolean NOT NULL DEFAULT false,
    recovery_codes         jsonb NOT NULL DEFAULT '[]'::jsonb,
    failed_attempts        integer NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    locked_until           timestamptz,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_session (
    id                 uuid PRIMARY KEY DEFAULT uuidv7(),
    admin_account_id   uuid NOT NULL REFERENCES admin_account(id) ON DELETE CASCADE,
    access_token_hash  text NOT NULL UNIQUE,
    refresh_token_hash text NOT NULL UNIQUE,
    access_expires_at  timestamptz NOT NULL,
    refresh_expires_at timestamptz NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    last_used_at       timestamptz,
    revoked_at         timestamptz
);
CREATE INDEX admin_session_account_idx ON admin_session (admin_account_id);

CREATE TABLE user_session (
    id                 uuid PRIMARY KEY DEFAULT uuidv7(),
    user_account_id    uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    access_token_hash  text NOT NULL UNIQUE,
    refresh_token_hash text NOT NULL UNIQUE,
    access_expires_at  timestamptz NOT NULL,
    refresh_expires_at timestamptz NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    last_used_at       timestamptz,
    revoked_at         timestamptz
);
CREATE INDEX user_session_account_idx ON user_session (user_account_id);

-- ============================================================
-- 2. 多租户：工作区、成员、项目与数据面 API Key
-- ============================================================
CREATE TABLE workspace (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    name        text NOT NULL,
    slug        text NOT NULL UNIQUE,
    status      text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended', 'closed')),
    zdr_enabled boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE workspace_member (
    workspace_id    uuid NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    user_account_id uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    role            text NOT NULL DEFAULT 'member'
        CHECK (role IN ('owner', 'admin', 'member')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_account_id)
);
CREATE INDEX workspace_member_user_account_idx ON workspace_member (user_account_id);

CREATE TABLE project (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id uuid NOT NULL REFERENCES workspace(id),
    name         text NOT NULL,
    slug         text NOT NULL,
    status       text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, slug),
    UNIQUE (id, workspace_id)
);

CREATE TABLE api_key (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id uuid NOT NULL REFERENCES workspace(id),
    project_id   uuid NOT NULL,
    name         text NOT NULL,
    key_prefix   text NOT NULL,
    key_hash     text NOT NULL UNIQUE,
    status       text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'revoked')),
    expires_at   timestamptz,
    last_used_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    revoked_at   timestamptz,
    FOREIGN KEY (project_id, workspace_id) REFERENCES project(id, workspace_id)
);
CREATE INDEX api_key_project_idx ON api_key (project_id);
CREATE INDEX api_key_workspace_active_idx ON api_key (workspace_id) WHERE status = 'active';

-- ============================================================
-- 3. 供应商、模型目录与路由
-- ============================================================
CREATE TABLE provider (
    id                     uuid PRIMARY KEY DEFAULT uuidv7(),
    name                   text NOT NULL UNIQUE,
    base_url               text NOT NULL,
    credential_ciphertext  text,
    credential_key_version text,
    status                 text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'disabled', 'archived')),
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE provider_model (
    id                uuid PRIMARY KEY DEFAULT uuidv7(),
    provider_id       uuid NOT NULL REFERENCES provider(id),
    upstream_model    text NOT NULL,
    protocol          text NOT NULL
        CHECK (protocol IN ('openai_chat', 'openai_responses', 'anthropic_messages')),
    capabilities_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    status            text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'disabled', 'archived')),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider_id, protocol, upstream_model)
);

CREATE TABLE model_group (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    name             text NOT NULL UNIQUE,
    description      text,
    routing_strategy text NOT NULL DEFAULT 'priority_weighted'
        CHECK (routing_strategy IN (
            'priority_weighted',
            'least_inflight',
            'least_latency',
            'cost_first',
            'sticky_cache'
        )),
    status           text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'disabled', 'archived')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE downstream_model (
    id                uuid PRIMARY KEY DEFAULT uuidv7(),
    model_group_id    uuid NOT NULL REFERENCES model_group(id),
    name              text NOT NULL UNIQUE,
    display_name      text,
    capabilities_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    status            text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'disabled', 'archived')),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX downstream_model_group_idx ON downstream_model (model_group_id);

CREATE TABLE route (
    id                  uuid PRIMARY KEY DEFAULT uuidv7(),
    downstream_model_id uuid NOT NULL REFERENCES downstream_model(id),
    provider_model_id   uuid NOT NULL REFERENCES provider_model(id),
    priority            integer NOT NULL DEFAULT 0,
    weight              integer NOT NULL DEFAULT 1 CHECK (weight >= 0),
    max_concurrency     integer CHECK (max_concurrency > 0),
    status              text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'disabled', 'archived')),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (downstream_model_id, provider_model_id)
);
CREATE INDEX route_provider_model_idx ON route (provider_model_id);

-- ============================================================
-- 4. 价格版本、钱包、调账流水与 Kafka 结算幂等水位
-- ============================================================
CREATE TABLE price_version (
    id                      uuid PRIMARY KEY DEFAULT uuidv7(),
    scope                   text NOT NULL CHECK (scope IN ('downstream', 'provider')),
    downstream_model_id     uuid REFERENCES downstream_model(id),
    provider_model_id       uuid REFERENCES provider_model(id),
    currency                char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    input_per_million       numeric(20,8) NOT NULL DEFAULT 0 CHECK (input_per_million >= 0),
    output_per_million      numeric(20,8) NOT NULL DEFAULT 0 CHECK (output_per_million >= 0),
    cache_read_per_million  numeric(20,8) NOT NULL DEFAULT 0 CHECK (cache_read_per_million >= 0),
    cache_write_per_million numeric(20,8) NOT NULL DEFAULT 0 CHECK (cache_write_per_million >= 0),
    effective_at            timestamptz NOT NULL,
    created_at              timestamptz NOT NULL DEFAULT now(),
    CHECK (
        (scope = 'downstream' AND downstream_model_id IS NOT NULL AND provider_model_id IS NULL)
        OR
        (scope = 'provider' AND provider_model_id IS NOT NULL AND downstream_model_id IS NULL)
    )
);
CREATE INDEX price_version_downstream_idx ON price_version (downstream_model_id, effective_at DESC);
CREATE INDEX price_version_provider_idx ON price_version (provider_model_id, effective_at DESC);

CREATE TABLE wallet (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id uuid NOT NULL UNIQUE REFERENCES workspace(id),
    currency     char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    status       text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended', 'closed')),
    balance      numeric(20,8) NOT NULL DEFAULT 0,
    version      bigint NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, workspace_id)
);

-- 平台运营人工/外部财务调账流水表，支持幂等键防重放与独立对账
CREATE TABLE wallet_adjustment (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    wallet_id       uuid NOT NULL,
    workspace_id    uuid NOT NULL,
    actor_admin_id  uuid REFERENCES admin_account(id) ON DELETE SET NULL,
    idempotency_key text,
    direction       text NOT NULL CHECK (direction IN ('credit', 'debit')),
    amount          numeric(20,8) NOT NULL CHECK (amount > 0),
    balance_after   numeric(20,8) NOT NULL,
    reason          text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (wallet_id, workspace_id) REFERENCES wallet(id, workspace_id),
    UNIQUE (wallet_id, idempotency_key)
);
CREATE INDEX wallet_adjustment_wallet_created_idx ON wallet_adjustment (wallet_id, created_at DESC);

-- 用于 Worker 批量消费 Kafka 结算事件时在同一 PG 事务内记录已处理的最大 Offset，实现严格 Exactly-Once
CREATE TABLE billing_offset_checkpoint (
    topic       text NOT NULL,
    partition   integer NOT NULL CHECK (partition >= 0),
    last_offset bigint NOT NULL CHECK (last_offset >= -1),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (topic, partition)
);

-- ============================================================
-- 5. 操作审计日志
-- ============================================================
CREATE TABLE audit_log (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id   uuid REFERENCES workspace(id) ON DELETE SET NULL,
    actor_admin_id uuid REFERENCES admin_account(id) ON DELETE SET NULL,
    actor_user_id  uuid REFERENCES user_account(id) ON DELETE SET NULL,
    action         text NOT NULL,
    object_type    text NOT NULL,
    object_id      text NOT NULL,
    before_json    jsonb,
    after_json     jsonb,
    ip             inet,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(actor_admin_id, actor_user_id) <= 1)
);
CREATE INDEX audit_log_workspace_created_idx ON audit_log (workspace_id, created_at DESC);
CREATE INDEX audit_log_actor_admin_created_idx ON audit_log (actor_admin_id, created_at DESC);
CREATE INDEX audit_log_actor_user_created_idx ON audit_log (actor_user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS billing_offset_checkpoint;
DROP TABLE IF EXISTS wallet_adjustment;
DROP TABLE IF EXISTS wallet;
DROP TABLE IF EXISTS price_version;
DROP TABLE IF EXISTS route;
DROP TABLE IF EXISTS downstream_model;
DROP TABLE IF EXISTS model_group;
DROP TABLE IF EXISTS provider_model;
DROP TABLE IF EXISTS provider;
DROP TABLE IF EXISTS api_key;
DROP TABLE IF EXISTS project;
DROP TABLE IF EXISTS workspace_member;
DROP TABLE IF EXISTS workspace;
DROP TABLE IF EXISTS user_session;
DROP TABLE IF EXISTS admin_session;
DROP TABLE IF EXISTS user_credential;
DROP TABLE IF EXISTS admin_credential;
DROP TABLE IF EXISTS admin_account;
DROP TABLE IF EXISTS user_account;
```

### 2.3 `sqlc` + `pgx/v5` 代码生成与定点金额映射规范

PostgreSQL 数据访问层**强制使用 `sqlc` 生成代码**，禁止在 Go 代码中手写业务 SQL 字符串或手写 `rows.Scan`。

#### 2.3.1 标准 `backend/sqlc.yaml` 配置

```yaml
version: "2"
sql:
  - engine: "postgresql"
    schema: "migrations"
    queries: "internal/infra/postgres/queries"
    gen:
      go:
        package: "sqlcdb"
        out: "internal/infra/postgres/sqlcdb"
        sql_package: "pgx/v5"
        emit_json_tags: false
        emit_empty_slices: true
        emit_pointers_for_null_types: true
        overrides:
          - db_type: "uuid"
            go_type:
              import: "github.com/google/uuid"
              type: "UUID"
          - db_type: "uuid"
            nullable: true
            go_type:
              import: "github.com/google/uuid"
              type: "UUID"
              pointer: true
          - db_type: "timestamptz"
            go_type: "time.Time"
          - db_type: "timestamptz"
            nullable: true
            go_type:
              type: "time.Time"
              pointer: true
          - db_type: "pg_catalog.jsonb"
            go_type:
              type: "byte"
              slice: true
          - db_type: "pg_catalog.jsonb"
            nullable: true
            go_type:
              type: "byte"
              slice: true
          - db_type: "inet"
            nullable: true
            go_type:
              import: "net/netip"
              type: "Addr"
              pointer: true
```

> **安全分层约束**：`emit_json_tags: false` 强制阻断在 `transport` 层直接把 `sqlcdb` 生成结构体序列化为 HTTP JSON 的偷懒写法，所有 API 出参必须显式转换为 `transport` 层的 `snake_case` DTO，避免误泄露 `password_hash`、`credential_ciphertext` 等数据库敏感列。

#### 2.3.2 金额列零分配 `int64` 映射与 `:batchexec` 规范

PostgreSQL 中 `numeric(20,8)` 与 Go 内存 `domain.Money`（`int64`，单位 $10^{-8}$）之间的转换**严禁经过 `float64`**，并在 `queries/*.sql` 中直接通过 SQL 精确整数缩放避免 `pgtype.Numeric` / `big.Int` 堆分配：
- **查询投影**：在 `SELECT` / `RETURNING` 中统一写作 `ROUND(balance * 100000000)::bigint AS balance_units`（`sqlc` 直接生成 `BalanceUnits int64`，在仓储层零成本强转为 `domain.Money(row.BalanceUnits)`）；
- **参数写入**：入参统一定义为 `sqlc.arg(delta_units)::bigint`，在 SQL 内写作 `(sqlc.arg(delta_units)::bigint::numeric / 100000000)`；
- **事务与流水线批处理**：多表或带审计日志的写操作通过 `infra/postgres.TxManager`（内部使用 `pool.Begin(ctx)` + `queries.WithTx(tx)`）执行；Worker 批量扣账与水位更新统一使用 `sqlc` 原生 `:batchexec` 注解生成 `pgx.Batch` 流水线调用：

```sql
-- backend/internal/infra/postgres/queries/wallet.sql 示例

-- name: GetWalletByWorkspaceID :one
SELECT id, workspace_id, currency, status,
       ROUND(balance * 100000000)::bigint AS balance_units,
       version, created_at, updated_at
FROM wallet
WHERE workspace_id = $1;

-- name: ApplyWalletBalanceDelta :one
UPDATE wallet
SET balance    = balance + (sqlc.arg(delta_units)::bigint::numeric / 100000000),
    version    = version + 1,
    updated_at = now()
WHERE id = sqlc.arg(wallet_id)
RETURNING id, workspace_id, currency, status,
          ROUND(balance * 100000000)::bigint AS balance_units,
          version, created_at, updated_at;

-- name: ApplyWalletBalanceDeltas :batchexec
UPDATE wallet
SET balance    = balance + (sqlc.arg(delta_units)::bigint::numeric / 100000000),
    version    = version + 1,
    updated_at = now()
WHERE id = sqlc.arg(wallet_id);

-- name: LockBillingOffsetCheckpoints :many
SELECT topic, partition, last_offset
FROM billing_offset_checkpoint
WHERE topic = sqlc.arg(topic)
  AND partition = ANY(sqlc.arg(partitions)::int4[])
FOR UPDATE;

-- name: UpsertBillingOffsetCheckpoints :batchexec
INSERT INTO billing_offset_checkpoint (topic, partition, last_offset, updated_at)
VALUES (sqlc.arg(topic), sqlc.arg(partition), sqlc.arg(last_offset), now())
ON CONFLICT (topic, partition)
DO UPDATE SET last_offset = EXCLUDED.last_offset, updated_at = now();
```

`int64` 最大值为 `9,223,372,036,854,775,807`，按 $10^{-8}$ 缩放可精确表示 `±92,233,720,368.54775807`（超过 922 亿货币单位），完全覆盖所有单笔计费、调账与钱包余额范围。

---

## 3. Redis 键空间实现规范

所有 Redis 键统一由 `backend/internal/infra/redis.KeyBuilder` 生成，前缀固定为 `hyperllm:{env}:`（`{env}` 来自 `HYPERLLM_ENV`，默认为 `local`，校验不得包含 `:` 或空白字符）：

| 用途 | 键名模板 | 数据类型与值格式 | 默认 TTL |
|---|---|---|---|
| API Key 鉴权缓存 | `hyperllm:{env}:auth:key:{sha256_hex}` | `String`（`snake_case` JSON：`CachedAPIKey`） | `5m`（吊销或工作区/项目/钱包状态变更时主动 `DEL`） |
| 工作区实时可用余额 | `hyperllm:{env}:wallet:{workspace_id}:available` | `String`（十进制 `int64` 整数，代表 $10^{-8}$ 货币单位） | `24h`（每次预扣/结算/调账自动续期） |
| 请求预扣冻结单 | `hyperllm:{env}:hold:{request_id}` | `String`（十进制 `int64` 整数，代表本单冻结单位数） | `1h`（结算或释放时立即 `DEL`） |
| 管理端调账幂等键 | `hyperllm:{env}:wallet:adj:{adjustment_id}` | `String`（固定 `"1"`，`SET NX EX`） | `300s` |
| 配置热更新广播频道 | `hyperllm:{env}:config:reload` | Pub/Sub Channel（消息体为触发时间戳或变更类型） | 无（唯一实时广播通道，配合 30s 定时兜底） |

`CachedAPIKey` JSON 序列化结构（全 `snake_case`）：

```json
{
  "api_key_id": "019...",
  "workspace_id": "019...",
  "project_id": "019...",
  "wallet_id": "019...",
  "currency": "USD",
  "status": "active",
  "workspace_status": "active",
  "wallet_status": "active",
  "expires_at": "2027-01-01T00:00:00Z",
  "zdr_enabled": false
}
```

---

## 4. Kafka Topic 与全 `snake_case` 事件 Schema 规范

### 4.1 Topic 规划

| Topic 名称 | Partition Key | 生产者 | 消费者组 | 用途 |
|---|---|---|---|---|
| `hyperllm.billing.v1` | `wallet_id` (UUID 字符串) | `gateway` | `hyperllm.worker.billing.v1` | 请求完成后的精确结算扣款事件；按 `wallet_id` 分区保证同一钱包落入固定分区并最大化单批聚合率 |
| `hyperllm.usage.v1` | `workspace_id` (UUID 字符串) | `gateway` | `hyperllm.worker.usage.v1` | 脱敏请求元数据与归档指针日志事件 |

> 配置热更新已统一收敛为 **Redis Pub/Sub (`hyperllm:{env}:config:reload`) + 30s 定时兜底**，不再设立独立的 Kafka 配置 Topic。

### 4.2 `BillingSettlementEvent` JSON 契约

```json
{
  "request_id": "0195f3e0-...",
  "wallet_id": "0195f3a1-...",
  "workspace_id": "0195f3a0-...",
  "price_version_id": "0195f3b2-...",
  "input_tokens": 95000,
  "output_tokens": 1000,
  "cache_read_tokens": 5000,
  "cache_write_tokens": 0,
  "usage_source": "upstream",
  "held_amount": "0.10525000",
  "amount": "0.10050000",
  "occurred_at": "2026-12-30T04:00:05.123Z"
}
```

### 4.3 `RequestLogEvent` JSON 契约

**严禁包含任何 Prompt 或响应文本内容**。所有字段名与 ClickHouse `hyperllm.request_log` 表列 1:1 完全对齐；响应归档指针与请求体归档指针共用 `archive_bucket`（共 11 个归档指针字段）：

```json
{
  "request_id": "0195f3e0-...",
  "occurred_at": "2026-12-30T04:00:00.010Z",
  "workspace_id": "0195f3a0-...",
  "project_id": "0195f3a5-...",
  "api_key_id": "0195f3a9-...",
  "wallet_id": "0195f3a1-...",
  "inbound_protocol": "anthropic_messages",
  "upstream_protocol": "openai_chat",
  "model": "claude-sonnet-4-5",
  "provider_id": "0195f3b0-...",
  "provider_model": "claude-sonnet-4-5",
  "stream": true,
  "status_code": 200,
  "outcome": "success",
  "error_type": null,
  "ttft_ms": 142,
  "duration_ms": 4890,
  "input_tokens": 95000,
  "output_tokens": 1000,
  "cache_read_tokens": 5000,
  "cache_write_tokens": 0,
  "usage_source": "upstream",
  "amount": "0.10050000",
  "currency": "USD",
  "zdr": false,
  "risk_flagged": false,
  "retention_tier": "standard",
  "archive_bucket": "hyperllm-archive",
  "archive_key": "standard/dt=2026-12-30/gateway-1-9f81c2.seg",
  "archive_offset": 1048576,
  "archive_length": 48210,
  "archive_record_offset": 12040,
  "archive_record_length": 3180,
  "request_archive_key": "standard/dt=2026-12-30/gateway-1-9f81c2.seg",
  "request_archive_offset": 524288,
  "request_archive_length": 112904,
  "request_archive_record_offset": 0,
  "request_archive_record_length": 400095
}
```

---

## 5. ClickHouse 表结构与 HTTP 读写规范

### 5.1 `hyperllm.request_log` DDL

布尔列采用 ClickHouse 原生 `Bool` 类型，与 `RequestLogEvent` 的 JSON `true`/`false` 零转换直接匹配：

```sql
CREATE DATABASE IF NOT EXISTS hyperllm;

CREATE TABLE IF NOT EXISTS hyperllm.request_log
(
    request_id                    UUID,
    occurred_at                   DateTime64(3, 'UTC') CODEC(Delta, ZSTD(1)),
    workspace_id                  UUID,
    project_id                    Nullable(UUID),
    api_key_id                    Nullable(UUID),
    wallet_id                     Nullable(UUID),
    inbound_protocol              LowCardinality(String),
    upstream_protocol             LowCardinality(Nullable(String)),
    model                         LowCardinality(String),
    provider_id                   Nullable(UUID),
    provider_model                LowCardinality(Nullable(String)),
    stream                        Bool,
    status_code                   UInt16,
    outcome                       LowCardinality(String),
    error_type                    LowCardinality(Nullable(String)),
    ttft_ms                       UInt32 CODEC(T64, ZSTD(1)),
    duration_ms                   UInt32 CODEC(T64, ZSTD(1)),
    input_tokens                  UInt64 CODEC(T64, ZSTD(1)),
    output_tokens                 UInt64 CODEC(T64, ZSTD(1)),
    cache_read_tokens             UInt64 CODEC(T64, ZSTD(1)),
    cache_write_tokens            UInt64 CODEC(T64, ZSTD(1)),
    usage_source                  LowCardinality(Nullable(String)),
    amount                        Decimal(20, 8),
    currency                      LowCardinality(Nullable(String)),
    zdr                           Bool DEFAULT false,
    risk_flagged                  Bool DEFAULT false,
    retention_tier                LowCardinality(String) DEFAULT 'standard',
    archive_bucket                LowCardinality(Nullable(String)),
    archive_key                   Nullable(String),
    archive_offset                UInt64 DEFAULT 0,
    archive_length                UInt32 DEFAULT 0,
    archive_record_offset         UInt32 DEFAULT 0,
    archive_record_length         UInt32 DEFAULT 0,
    request_archive_key           Nullable(String),
    request_archive_offset        UInt64 DEFAULT 0,
    request_archive_length        UInt32 DEFAULT 0,
    request_archive_record_offset UInt32 DEFAULT 0,
    request_archive_record_length UInt32 DEFAULT 0
)
ENGINE = ReplacingMergeTree()
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (workspace_id, occurred_at, request_id)
SETTINGS index_granularity = 8192;
```

### 5.2 Go 客户端交互要求（`backend/internal/infra/clickhouse`）

1. **批量写入**：`worker` 将一批 `RequestLogEvent` 编码为换行分隔的 `snake_case` JSON（NDJSON），通过 `compress/gzip` 压缩后 `POST` 至 `http://<host>:8123/?database=hyperllm&date_time_input_format=best_effort&query=INSERT+INTO+hyperllm.request_log+FORMAT+JSONEachRow`，设置请求头 `Content-Encoding: gzip`。
2. **安全参数化查询与免 `COUNT(*)` 分页**：
   - 所有过滤条件通过 URL 查询参数 `param_<name>=<val>` 配合 SQL 占位符 `{name:Type}`（如 `WHERE workspace_id = {workspace_id:UUID}`）绑定，**严禁字符串拼接 SQL**；
   - 开启 `output_format_json_quote_decimals=1` 与 `date_time_output_format=iso` 确保 `Decimal(20,8)` 以精确字符串返回；
   - 请求 `LIMIT {limit_plus_one:UInt32} OFFSET {offset:UInt32}`（传入 `limit + 1`），若返回行数 `> limit`，则截取前 `limit` 条并置 `has_more = true`，绝不在分页接口执行全表 `COUNT(*)`。

---

## 6. RustFS / S3 对象存储布局与生命周期规则

- **客户端选型**：`github.com/aws/aws-sdk-go-v2/service/s3`，强制开启 `UsePathStyle = true` 以兼容本地 RustFS / MinIO 与云端 S3。
- **默认 Bucket**：`hyperllm-archive`（通过环境变量 `HYPERLLM_ARCHIVE_BUCKET` 配置）。
- **对象 Key 命名规范**：
  ```text
  {tier_prefix}dt={YYYY-MM-DD}/{node_id}-{segment_uuid}.seg
  ```
- **三级保留层级与 S3 Lifecycle 自动清理规则**（启动时幂等调用 `PutBucketLifecycleConfiguration` 设置）：

| 保留层级 (`RetentionTier`) | 适用条件 | 对象前缀 (`tier_prefix`) | 物理保留天数 | Lifecycle 规则 ID |
|---|---|---|---|---|
| `standard` | 工作区 `zdr_enabled = false` | `standard/` | **90 天** | `expire-standard-90d` |
| `zdr` | 工作区 `zdr_enabled = true` 且 `risk_flagged = false` | `zdr/` | **7 天** | `expire-zdr-7d` |
| `zdr_flagged` | 工作区 `zdr_enabled = true` 且 `risk_flagged = true` | `zdr-flagged/` | **30 天** | `expire-zdr_flagged-30d` |
