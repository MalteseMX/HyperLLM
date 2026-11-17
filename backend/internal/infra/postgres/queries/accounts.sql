-- name: CreateAdminAccount :one
INSERT INTO admin_account (email, display_name, role)
VALUES (sqlc.arg(email), sqlc.arg(display_name), sqlc.arg(role))
RETURNING id, email, display_name, role, status, created_at, updated_at;

-- name: GetAdminAccountByID :one
SELECT a.id, a.email, a.display_name, a.role, a.status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       a.created_at, a.updated_at
FROM admin_account a
LEFT JOIN admin_credential c ON c.admin_account_id = a.id
WHERE a.id = $1;

-- name: GetAdminAccountByEmail :one
SELECT a.id, a.email, a.display_name, a.role, a.status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       a.created_at, a.updated_at
FROM admin_account a
LEFT JOIN admin_credential c ON c.admin_account_id = a.id
WHERE a.email = $1;

-- name: ListAdminAccounts :many
SELECT a.id, a.email, a.display_name, a.role, a.status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       a.created_at, a.updated_at
FROM admin_account a
LEFT JOIN admin_credential c ON c.admin_account_id = a.id
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: UpdateAdminAccount :one
UPDATE admin_account
SET email        = sqlc.arg(email),
    display_name = sqlc.arg(display_name),
    role         = sqlc.arg(role),
    status       = sqlc.arg(status),
    updated_at   = now()
WHERE id = sqlc.arg(id)
RETURNING id, email, display_name, role, status, created_at, updated_at;

-- name: LockActiveSuperAdmins :many
SELECT id
FROM admin_account
WHERE role = 'super_admin' AND status = 'active'
FOR UPDATE;

-- name: InsertAdminCredential :exec
INSERT INTO admin_credential (admin_account_id, password_hash)
VALUES (sqlc.arg(admin_account_id), sqlc.arg(password_hash));

-- name: GetAdminCredentialForUpdate :one
SELECT admin_account_id, password_hash, totp_secret_ciphertext, totp_key_version,
       totp_enabled, recovery_codes, failed_attempts, locked_until, created_at, updated_at
FROM admin_credential
WHERE admin_account_id = $1
FOR UPDATE;

-- name: GetAdminAuthByEmail :one
SELECT a.id, a.email, a.display_name, a.role, a.status, a.created_at, a.updated_at,
       c.password_hash, c.totp_secret_ciphertext, c.totp_key_version,
       c.totp_enabled, c.recovery_codes, c.failed_attempts, c.locked_until
FROM admin_account a
JOIN admin_credential c ON c.admin_account_id = a.id
WHERE a.email = $1
FOR UPDATE OF c;

-- name: UpdateAdminLoginFailure :exec
UPDATE admin_credential
SET failed_attempts = sqlc.arg(failed_attempts),
    locked_until    = sqlc.arg(locked_until),
    updated_at      = now()
WHERE admin_account_id = sqlc.arg(admin_account_id);

-- name: ResetAdminLoginFailures :exec
UPDATE admin_credential
SET failed_attempts = 0,
    locked_until    = NULL,
    updated_at      = now()
WHERE admin_account_id = $1;

-- name: SetAdminTOTPSecret :exec
UPDATE admin_credential
SET totp_secret_ciphertext = sqlc.arg(totp_secret_ciphertext),
    totp_key_version       = sqlc.arg(totp_key_version),
    totp_enabled           = false,
    updated_at             = now()
WHERE admin_account_id = sqlc.arg(admin_account_id);

-- name: EnableAdminTOTP :exec
UPDATE admin_credential
SET totp_enabled   = true,
    recovery_codes = sqlc.arg(recovery_codes),
    updated_at     = now()
WHERE admin_account_id = sqlc.arg(admin_account_id);

-- name: UpdateAdminRecoveryCodes :exec
UPDATE admin_credential
SET recovery_codes = sqlc.arg(recovery_codes),
    updated_at     = now()
WHERE admin_account_id = sqlc.arg(admin_account_id);

-- name: InsertAdminSession :one
INSERT INTO admin_session (
    admin_account_id, access_token_hash, refresh_token_hash,
    access_expires_at, refresh_expires_at
)
VALUES (
    sqlc.arg(admin_account_id), sqlc.arg(access_token_hash), sqlc.arg(refresh_token_hash),
    sqlc.arg(access_expires_at), sqlc.arg(refresh_expires_at)
)
RETURNING id, admin_account_id, access_token_hash, refresh_token_hash,
          access_expires_at, refresh_expires_at, created_at, last_used_at, revoked_at;

-- name: GetAdminSessionByAccessHash :one
SELECT s.id, s.admin_account_id, s.access_token_hash, s.refresh_token_hash,
       s.access_expires_at, s.refresh_expires_at, s.created_at, s.last_used_at, s.revoked_at,
       a.email, a.display_name, a.role, a.status AS account_status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       a.created_at AS account_created_at, a.updated_at AS account_updated_at
FROM admin_session s
JOIN admin_account a ON a.id = s.admin_account_id
LEFT JOIN admin_credential c ON c.admin_account_id = a.id
WHERE s.access_token_hash = $1;

-- name: GetAdminSessionByRefreshHashForUpdate :one
SELECT s.id, s.admin_account_id, s.access_token_hash, s.refresh_token_hash,
       s.access_expires_at, s.refresh_expires_at, s.created_at, s.last_used_at, s.revoked_at,
       a.status AS account_status
FROM admin_session s
JOIN admin_account a ON a.id = s.admin_account_id
WHERE s.refresh_token_hash = $1
FOR UPDATE OF s;

-- name: RotateAdminSession :one
UPDATE admin_session
SET access_token_hash  = sqlc.arg(access_token_hash),
    refresh_token_hash = sqlc.arg(refresh_token_hash),
    access_expires_at  = sqlc.arg(access_expires_at),
    refresh_expires_at = sqlc.arg(refresh_expires_at),
    last_used_at       = now()
WHERE id = sqlc.arg(id)
RETURNING id, admin_account_id, access_token_hash, refresh_token_hash,
          access_expires_at, refresh_expires_at, created_at, last_used_at, revoked_at;

-- name: RevokeAdminSessionByAccessHash :exec
UPDATE admin_session
SET revoked_at = now()
WHERE access_token_hash = $1 AND revoked_at IS NULL;

-- name: RevokeAllAdminSessionsByAccountID :exec
UPDATE admin_session
SET revoked_at = now()
WHERE admin_account_id = $1 AND revoked_at IS NULL;

-- ============================================================
-- User Accounts, Credentials & Sessions
-- ============================================================

-- name: CreateUserAccount :one
INSERT INTO user_account (email, display_name)
VALUES (sqlc.arg(email), sqlc.arg(display_name))
RETURNING id, email, display_name, status, created_at, updated_at;

-- name: GetUserAccountByID :one
SELECT u.id, u.email, u.display_name, u.status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       u.created_at, u.updated_at
FROM user_account u
LEFT JOIN user_credential c ON c.user_account_id = u.id
WHERE u.id = $1;

-- name: GetUserAccountByEmail :one
SELECT u.id, u.email, u.display_name, u.status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       u.created_at, u.updated_at
FROM user_account u
LEFT JOIN user_credential c ON c.user_account_id = u.id
WHERE u.email = $1;

-- name: ListUserAccounts :many
SELECT u.id, u.email, u.display_name, u.status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       u.created_at, u.updated_at
FROM user_account u
LEFT JOIN user_credential c ON c.user_account_id = u.id
ORDER BY u.created_at DESC, u.id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: UpdateUserAccount :one
UPDATE user_account
SET email        = sqlc.arg(email),
    display_name = sqlc.arg(display_name),
    status       = sqlc.arg(status),
    updated_at   = now()
WHERE id = sqlc.arg(id)
RETURNING id, email, display_name, status, created_at, updated_at;

-- name: InsertUserCredential :exec
INSERT INTO user_credential (user_account_id, password_hash)
VALUES (sqlc.arg(user_account_id), sqlc.arg(password_hash));

-- name: GetUserCredentialForUpdate :one
SELECT user_account_id, password_hash, totp_secret_ciphertext, totp_key_version,
       totp_enabled, recovery_codes, failed_attempts, locked_until, created_at, updated_at
FROM user_credential
WHERE user_account_id = $1
FOR UPDATE;

-- name: GetUserAuthByEmail :one
SELECT u.id, u.email, u.display_name, u.status, u.created_at, u.updated_at,
       c.password_hash, c.totp_secret_ciphertext, c.totp_key_version,
       c.totp_enabled, c.recovery_codes, c.failed_attempts, c.locked_until
FROM user_account u
JOIN user_credential c ON c.user_account_id = u.id
WHERE u.email = $1
FOR UPDATE OF c;

-- name: UpdateUserLoginFailure :exec
UPDATE user_credential
SET failed_attempts = sqlc.arg(failed_attempts),
    locked_until    = sqlc.arg(locked_until),
    updated_at      = now()
WHERE user_account_id = sqlc.arg(user_account_id);

-- name: ResetUserLoginFailures :exec
UPDATE user_credential
SET failed_attempts = 0,
    locked_until    = NULL,
    updated_at      = now()
WHERE user_account_id = $1;

-- name: SetUserTOTPSecret :exec
UPDATE user_credential
SET totp_secret_ciphertext = sqlc.arg(totp_secret_ciphertext),
    totp_key_version       = sqlc.arg(totp_key_version),
    totp_enabled           = false,
    updated_at             = now()
WHERE user_account_id = sqlc.arg(user_account_id);

-- name: EnableUserTOTP :exec
UPDATE user_credential
SET totp_enabled   = true,
    recovery_codes = sqlc.arg(recovery_codes),
    updated_at     = now()
WHERE user_account_id = sqlc.arg(user_account_id);

-- name: UpdateUserRecoveryCodes :exec
UPDATE user_credential
SET recovery_codes = sqlc.arg(recovery_codes),
    updated_at     = now()
WHERE user_account_id = sqlc.arg(user_account_id);

-- name: InsertUserSession :one
INSERT INTO user_session (
    user_account_id, access_token_hash, refresh_token_hash,
    access_expires_at, refresh_expires_at
)
VALUES (
    sqlc.arg(user_account_id), sqlc.arg(access_token_hash), sqlc.arg(refresh_token_hash),
    sqlc.arg(access_expires_at), sqlc.arg(refresh_expires_at)
)
RETURNING id, user_account_id, access_token_hash, refresh_token_hash,
          access_expires_at, refresh_expires_at, created_at, last_used_at, revoked_at;

-- name: GetUserSessionByAccessHash :one
SELECT s.id, s.user_account_id, s.access_token_hash, s.refresh_token_hash,
       s.access_expires_at, s.refresh_expires_at, s.created_at, s.last_used_at, s.revoked_at,
       u.email, u.display_name, u.status AS account_status,
       COALESCE(c.totp_enabled, false) AS totp_enabled,
       u.created_at AS account_created_at, u.updated_at AS account_updated_at
FROM user_session s
JOIN user_account u ON u.id = s.user_account_id
LEFT JOIN user_credential c ON c.user_account_id = u.id
WHERE s.access_token_hash = $1;

-- name: GetUserSessionByRefreshHashForUpdate :one
SELECT s.id, s.user_account_id, s.access_token_hash, s.refresh_token_hash,
       s.access_expires_at, s.refresh_expires_at, s.created_at, s.last_used_at, s.revoked_at,
       u.status AS account_status
FROM user_session s
JOIN user_account u ON u.id = s.user_account_id
WHERE s.refresh_token_hash = $1
FOR UPDATE OF s;

-- name: RotateUserSession :one
UPDATE user_session
SET access_token_hash  = sqlc.arg(access_token_hash),
    refresh_token_hash = sqlc.arg(refresh_token_hash),
    access_expires_at  = sqlc.arg(access_expires_at),
    refresh_expires_at = sqlc.arg(refresh_expires_at),
    last_used_at       = now()
WHERE id = sqlc.arg(id)
RETURNING id, user_account_id, access_token_hash, refresh_token_hash,
          access_expires_at, refresh_expires_at, created_at, last_used_at, revoked_at;

-- name: RevokeUserSessionByAccessHash :exec
UPDATE user_session
SET revoked_at = now()
WHERE access_token_hash = $1 AND revoked_at IS NULL;

-- name: RevokeAllUserSessionsByAccountID :exec
UPDATE user_session
SET revoked_at = now()
WHERE user_account_id = $1 AND revoked_at IS NULL;
