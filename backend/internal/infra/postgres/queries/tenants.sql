-- name: CreateWorkspace :one
INSERT INTO workspace (name, slug, zdr_enabled)
VALUES (sqlc.arg(name), sqlc.arg(slug), sqlc.arg(zdr_enabled))
RETURNING id, name, slug, status, zdr_enabled, created_at, updated_at;

-- name: GetWorkspaceByID :one
SELECT id, name, slug, status, zdr_enabled, created_at, updated_at
FROM workspace
WHERE id = $1;

-- name: GetWorkspaceByIDForUpdate :one
SELECT id, name, slug, status, zdr_enabled, created_at, updated_at
FROM workspace
WHERE id = $1
FOR UPDATE;

-- name: ListWorkspaces :many
SELECT id, name, slug, status, zdr_enabled, created_at, updated_at
FROM workspace
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: ListWorkspacesByUserID :many
SELECT w.id, w.name, w.slug, w.status, w.zdr_enabled, w.created_at, w.updated_at
FROM workspace w
JOIN workspace_member wm ON wm.workspace_id = w.id
WHERE wm.user_account_id = $1
ORDER BY w.created_at DESC, w.id DESC;

-- name: UpdateWorkspace :one
UPDATE workspace
SET name        = sqlc.arg(name),
    slug        = sqlc.arg(slug),
    status      = sqlc.arg(status),
    zdr_enabled = sqlc.arg(zdr_enabled),
    updated_at  = now()
WHERE id = sqlc.arg(id)
RETURNING id, name, slug, status, zdr_enabled, created_at, updated_at;

-- name: AddWorkspaceMember :one
INSERT INTO workspace_member (workspace_id, user_account_id, role)
VALUES (sqlc.arg(workspace_id), sqlc.arg(user_account_id), sqlc.arg(role))
RETURNING workspace_id, user_account_id, role, created_at;

-- name: GetWorkspaceMember :one
SELECT wm.workspace_id, wm.user_account_id, wm.role, wm.created_at,
       u.email, u.display_name
FROM workspace_member wm
JOIN user_account u ON u.id = wm.user_account_id
WHERE wm.workspace_id = sqlc.arg(workspace_id)
  AND wm.user_account_id = sqlc.arg(user_account_id);

-- name: ListWorkspaceMembers :many
SELECT wm.workspace_id, wm.user_account_id, wm.role, wm.created_at,
       u.email, u.display_name
FROM workspace_member wm
JOIN user_account u ON u.id = wm.user_account_id
WHERE wm.workspace_id = $1
ORDER BY wm.created_at ASC, wm.user_account_id ASC;

-- name: UpdateWorkspaceMemberRole :one
UPDATE workspace_member
SET role = sqlc.arg(role)
WHERE workspace_id = sqlc.arg(workspace_id)
  AND user_account_id = sqlc.arg(user_account_id)
RETURNING workspace_id, user_account_id, role, created_at;

-- name: DeleteWorkspaceMember :execrows
DELETE FROM workspace_member
WHERE workspace_id = sqlc.arg(workspace_id)
  AND user_account_id = sqlc.arg(user_account_id);

-- name: CountWorkspaceOwners :one
SELECT count(*)::bigint AS owner_count
FROM workspace_member
WHERE workspace_id = $1 AND role = 'owner';

-- name: CreateProject :one
INSERT INTO project (workspace_id, name, slug)
VALUES (sqlc.arg(workspace_id), sqlc.arg(name), sqlc.arg(slug))
RETURNING id, workspace_id, name, slug, status, created_at, updated_at;

-- name: GetProjectByID :one
SELECT id, workspace_id, name, slug, status, created_at, updated_at
FROM project
WHERE id = $1;

-- name: ListProjectsByWorkspaceID :many
SELECT id, workspace_id, name, slug, status, created_at, updated_at
FROM project
WHERE workspace_id = $1
ORDER BY created_at DESC, id DESC;

-- name: UpdateProject :one
UPDATE project
SET name       = sqlc.arg(name),
    slug       = sqlc.arg(slug),
    status     = sqlc.arg(status),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING id, workspace_id, name, slug, status, created_at, updated_at;

-- name: CreateAPIKey :one
INSERT INTO api_key (workspace_id, project_id, name, key_prefix, key_hash, expires_at)
VALUES (
    sqlc.arg(workspace_id), sqlc.arg(project_id), sqlc.arg(name),
    sqlc.arg(key_prefix), sqlc.arg(key_hash), sqlc.arg(expires_at)
)
RETURNING id, workspace_id, project_id, name, key_prefix, key_hash,
          status, expires_at, last_used_at, created_at, revoked_at;

-- name: GetAPIKeyByID :one
SELECT id, workspace_id, project_id, name, key_prefix, key_hash,
       status, expires_at, last_used_at, created_at, revoked_at
FROM api_key
WHERE id = $1;

-- name: ListAPIKeysByProjectID :many
SELECT id, workspace_id, project_id, name, key_prefix, key_hash,
       status, expires_at, last_used_at, created_at, revoked_at
FROM api_key
WHERE project_id = $1
ORDER BY created_at DESC, id DESC;

-- name: RevokeAPIKeyByID :one
UPDATE api_key
SET status     = 'revoked',
    revoked_at = COALESCE(revoked_at, now())
WHERE id = $1
RETURNING id, workspace_id, project_id, name, key_prefix, key_hash,
          status, expires_at, last_used_at, created_at, revoked_at;

-- name: ListActiveAPIKeyHashesByWorkspaceID :many
SELECT key_hash
FROM api_key
WHERE workspace_id = $1 AND status = 'active';

-- name: ListActiveAPIKeyHashesByProjectID :many
SELECT key_hash
FROM api_key
WHERE project_id = $1 AND status = 'active';
