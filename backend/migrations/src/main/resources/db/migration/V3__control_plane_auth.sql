CREATE TABLE admin_credential (
    admin_account_id uuid PRIMARY KEY REFERENCES admin_account(id) ON DELETE CASCADE,
    password_hash text NOT NULL,
    totp_secret_ciphertext text,
    totp_enabled boolean NOT NULL DEFAULT false,
    recovery_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
    failed_attempts integer NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    locked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_credential (
    user_account_id uuid PRIMARY KEY REFERENCES user_account(id) ON DELETE CASCADE,
    password_hash text NOT NULL,
    totp_secret_ciphertext text,
    totp_enabled boolean NOT NULL DEFAULT false,
    recovery_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
    failed_attempts integer NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    locked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_session (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    admin_account_id uuid NOT NULL REFERENCES admin_account(id) ON DELETE CASCADE,
    access_token_hash text NOT NULL UNIQUE,
    refresh_token_hash text NOT NULL UNIQUE,
    access_expires_at timestamptz NOT NULL,
    refresh_expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at timestamptz
);

CREATE INDEX admin_session_account_idx ON admin_session (admin_account_id);

CREATE TABLE user_session (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_account_id uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    access_token_hash text NOT NULL UNIQUE,
    refresh_token_hash text NOT NULL UNIQUE,
    access_expires_at timestamptz NOT NULL,
    refresh_expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at timestamptz
);

CREATE INDEX user_session_account_idx ON user_session (user_account_id);
