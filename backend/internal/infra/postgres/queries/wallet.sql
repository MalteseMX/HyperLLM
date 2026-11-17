-- name: CreateWallet :one
INSERT INTO wallet (workspace_id, currency)
VALUES (sqlc.arg(workspace_id), sqlc.arg(currency))
RETURNING id, workspace_id, currency, status,
          ROUND(balance * 100000000)::bigint AS balance_units,
          version, created_at, updated_at;

-- name: GetWalletByWorkspaceID :one
SELECT id, workspace_id, currency, status,
       ROUND(balance * 100000000)::bigint AS balance_units,
       version, created_at, updated_at
FROM wallet
WHERE workspace_id = $1;

-- name: GetWalletByWorkspaceIDForUpdate :one
SELECT id, workspace_id, currency, status,
       ROUND(balance * 100000000)::bigint AS balance_units,
       version, created_at, updated_at
FROM wallet
WHERE workspace_id = $1
FOR UPDATE;

-- name: UpdateWalletStatus :one
UPDATE wallet
SET status     = sqlc.arg(status),
    updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id)
RETURNING id, workspace_id, currency, status,
          ROUND(balance * 100000000)::bigint AS balance_units,
          version, created_at, updated_at;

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

-- name: InsertWalletAdjustment :one
INSERT INTO wallet_adjustment (
    wallet_id,
    workspace_id,
    actor_admin_id,
    idempotency_key,
    direction,
    amount,
    balance_after,
    reason
)
VALUES (
    sqlc.arg(wallet_id),
    sqlc.arg(workspace_id),
    sqlc.arg(actor_admin_id),
    sqlc.arg(idempotency_key),
    sqlc.arg(direction),
    (sqlc.arg(amount_units)::bigint::numeric / 100000000),
    (sqlc.arg(balance_after_units)::bigint::numeric / 100000000),
    sqlc.arg(reason)
)
RETURNING id, wallet_id, workspace_id, actor_admin_id, idempotency_key, direction,
          ROUND(amount * 100000000)::bigint AS amount_units,
          ROUND(balance_after * 100000000)::bigint AS balance_after_units,
          reason, created_at;

-- name: GetWalletAdjustmentByIdempotencyKey :one
SELECT id, wallet_id, workspace_id, actor_admin_id, idempotency_key, direction,
       ROUND(amount * 100000000)::bigint AS amount_units,
       ROUND(balance_after * 100000000)::bigint AS balance_after_units,
       reason, created_at
FROM wallet_adjustment
WHERE wallet_id = sqlc.arg(wallet_id)
  AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: ListWalletAdjustments :many
SELECT id, wallet_id, workspace_id, actor_admin_id, idempotency_key, direction,
       ROUND(amount * 100000000)::bigint AS amount_units,
       ROUND(balance_after * 100000000)::bigint AS balance_after_units,
       reason, created_at
FROM wallet_adjustment
WHERE workspace_id = sqlc.arg(workspace_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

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
