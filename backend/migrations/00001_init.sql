-- +goose Up
-- Requires PostgreSQL 18+ built-in uuidv7()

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
