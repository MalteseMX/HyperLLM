-- PostgreSQL 18+ is required for uuidv7().

CREATE TABLE user_account (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    email text NOT NULL UNIQUE,
    display_name text,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_account (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    email text NOT NULL UNIQUE,
    display_name text,
    role text NOT NULL DEFAULT 'admin',
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE workspace (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL,
    slug text NOT NULL UNIQUE,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE workspace_member (
    workspace_id uuid NOT NULL REFERENCES workspace(id),
    user_account_id uuid NOT NULL REFERENCES user_account(id),
    role text NOT NULL DEFAULT 'member'
        CHECK (role IN ('owner', 'admin', 'member')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_account_id)
);

CREATE INDEX workspace_member_user_account_idx
    ON workspace_member (user_account_id);

CREATE TABLE project (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id uuid NOT NULL REFERENCES workspace(id),
    name text NOT NULL,
    slug text NOT NULL,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, slug),
    UNIQUE (id, workspace_id)
);

CREATE TABLE api_key (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id uuid NOT NULL REFERENCES workspace(id),
    project_id uuid NOT NULL,
    name text NOT NULL,
    key_prefix text NOT NULL,
    key_hash text NOT NULL UNIQUE,
    status text NOT NULL DEFAULT 'active',
    expires_at timestamptz,
    last_used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    FOREIGN KEY (project_id, workspace_id) REFERENCES project(id, workspace_id)
);

CREATE INDEX api_key_project_idx ON api_key (project_id);

CREATE TABLE provider (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL UNIQUE,
    base_url text NOT NULL,
    credential_ciphertext text,
    credential_key_version text,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE provider_model (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    provider_id uuid NOT NULL REFERENCES provider(id),
    upstream_model text NOT NULL,
    protocol text NOT NULL
        CHECK (protocol IN ('openai_chat', 'openai_responses', 'anthropic_messages')),
    capabilities_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider_id, protocol, upstream_model)
);

CREATE TABLE model_group (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL UNIQUE,
    description text,
    routing_strategy text NOT NULL DEFAULT 'priority_weighted',
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE downstream_model (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    model_group_id uuid NOT NULL REFERENCES model_group(id),
    name text NOT NULL UNIQUE,
    display_name text,
    capabilities_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE route (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    downstream_model_id uuid NOT NULL REFERENCES downstream_model(id),
    provider_model_id uuid NOT NULL REFERENCES provider_model(id),
    priority integer NOT NULL DEFAULT 0,
    weight integer NOT NULL DEFAULT 1 CHECK (weight >= 0),
    max_concurrency integer CHECK (max_concurrency > 0),
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (downstream_model_id, provider_model_id)
);

CREATE TABLE price_version (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    scope text NOT NULL CHECK (scope IN ('downstream', 'provider')),
    downstream_model_id uuid REFERENCES downstream_model(id),
    provider_model_id uuid REFERENCES provider_model(id),
    currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    input_per_million numeric(20,8) NOT NULL DEFAULT 0 CHECK (input_per_million >= 0),
    output_per_million numeric(20,8) NOT NULL DEFAULT 0 CHECK (output_per_million >= 0),
    cache_read_per_million numeric(20,8) NOT NULL DEFAULT 0 CHECK (cache_read_per_million >= 0),
    cache_write_per_million numeric(20,8) NOT NULL DEFAULT 0 CHECK (cache_write_per_million >= 0),
    effective_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (
        (scope = 'downstream' AND downstream_model_id IS NOT NULL AND provider_model_id IS NULL)
        OR
        (scope = 'provider' AND provider_model_id IS NOT NULL AND downstream_model_id IS NULL)
    )
);

CREATE INDEX price_version_downstream_idx
    ON price_version (downstream_model_id, effective_at DESC);

CREATE INDEX price_version_provider_idx
    ON price_version (provider_model_id, effective_at DESC);

CREATE TABLE wallet (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id uuid NOT NULL UNIQUE REFERENCES workspace(id),
    currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, workspace_id)
);

CREATE TABLE wallet_balance (
    wallet_id uuid PRIMARY KEY REFERENCES wallet(id),
    balance numeric(20,8) NOT NULL DEFAULT 0,
    version bigint NOT NULL DEFAULT 0 CHECK (version >= 0),
    last_applied_ledger_seq bigint NOT NULL DEFAULT 0
        CHECK (last_applied_ledger_seq >= 0),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ledger (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    seq bigserial NOT NULL UNIQUE,
    request_id uuid NOT NULL UNIQUE,
    wallet_id uuid NOT NULL,
    workspace_id uuid NOT NULL REFERENCES workspace(id),
    price_version_id uuid NOT NULL REFERENCES price_version(id),
    input_tokens bigint NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens bigint NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    cache_read_tokens bigint NOT NULL DEFAULT 0 CHECK (cache_read_tokens >= 0),
    cache_write_tokens bigint NOT NULL DEFAULT 0 CHECK (cache_write_tokens >= 0),
    usage_source text NOT NULL CHECK (usage_source IN ('upstream', 'estimated')),
    held_amount numeric(20,8) NOT NULL CHECK (held_amount >= 0),
    amount numeric(20,8) NOT NULL CHECK (amount >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (wallet_id, workspace_id) REFERENCES wallet(id, workspace_id)
);

CREATE INDEX ledger_wallet_seq_idx ON ledger (wallet_id, seq);
CREATE INDEX ledger_created_at_idx ON ledger (created_at);

CREATE TABLE audit_log (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    workspace_id uuid REFERENCES workspace(id) ON DELETE SET NULL,
    actor_admin_id uuid REFERENCES admin_account(id) ON DELETE SET NULL,
    actor_user_id uuid REFERENCES user_account(id) ON DELETE SET NULL,
    action text NOT NULL,
    object_type text NOT NULL,
    object_id text NOT NULL,
    before_json jsonb,
    after_json jsonb,
    ip inet,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(actor_admin_id, actor_user_id) <= 1)
);

CREATE INDEX audit_log_workspace_created_idx
    ON audit_log (workspace_id, created_at DESC);

CREATE INDEX audit_log_actor_admin_created_idx
    ON audit_log (actor_admin_id, created_at DESC);

CREATE INDEX audit_log_actor_user_created_idx
    ON audit_log (actor_user_id, created_at DESC);
