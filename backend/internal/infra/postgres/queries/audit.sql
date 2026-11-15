-- name: InsertAuditLog :one
INSERT INTO audit_log (
    workspace_id,
    actor_admin_id,
    actor_user_id,
    action,
    object_type,
    object_id,
    before_json,
    after_json,
    ip
)
VALUES (
    sqlc.arg(workspace_id),
    sqlc.arg(actor_admin_id),
    sqlc.arg(actor_user_id),
    sqlc.arg(action),
    sqlc.arg(object_type),
    sqlc.arg(object_id),
    sqlc.arg(before_json),
    sqlc.arg(after_json),
    sqlc.arg(ip)
)
RETURNING id, workspace_id, actor_admin_id, actor_user_id, action, object_type, object_id, before_json, after_json, ip, created_at;

-- name: ListAuditLogsByWorkspace :many
SELECT id, workspace_id, actor_admin_id, actor_user_id, action, object_type, object_id, before_json, after_json, ip, created_at
FROM audit_log
WHERE workspace_id = sqlc.arg(workspace_id)::uuid
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: ListAuditLogsByAdmin :many
SELECT id, workspace_id, actor_admin_id, actor_user_id, action, object_type, object_id, before_json, after_json, ip, created_at
FROM audit_log
WHERE actor_admin_id = sqlc.arg(actor_admin_id)::uuid
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: ListAuditLogsByUser :many
SELECT id, workspace_id, actor_admin_id, actor_user_id, action, object_type, object_id, before_json, after_json, ip, created_at
FROM audit_log
WHERE actor_user_id = sqlc.arg(actor_user_id)::uuid
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: ListAuditLogs :many
SELECT id, workspace_id, actor_admin_id, actor_user_id, action, object_type, object_id, before_json, after_json, ip, created_at
FROM audit_log
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;
