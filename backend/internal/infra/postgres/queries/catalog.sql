-- name: CreateProvider :one
INSERT INTO provider (name, base_url, credential_ciphertext, credential_key_version)
VALUES (
    sqlc.arg(name), sqlc.arg(base_url),
    sqlc.arg(credential_ciphertext), sqlc.arg(credential_key_version)
)
RETURNING id, name, base_url, credential_ciphertext, credential_key_version, status, created_at, updated_at;

-- name: GetProviderByID :one
SELECT id, name, base_url, credential_ciphertext, credential_key_version, status, created_at, updated_at
FROM provider
WHERE id = $1;

-- name: ListProviders :many
SELECT id, name, base_url, credential_ciphertext, credential_key_version, status, created_at, updated_at
FROM provider
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: UpdateProvider :one
UPDATE provider
SET name       = sqlc.arg(name),
    base_url   = sqlc.arg(base_url),
    status     = sqlc.arg(status),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING id, name, base_url, credential_ciphertext, credential_key_version, status, created_at, updated_at;

-- name: UpdateProviderCredential :one
UPDATE provider
SET credential_ciphertext  = sqlc.arg(credential_ciphertext),
    credential_key_version = sqlc.arg(credential_key_version),
    updated_at             = now()
WHERE id = sqlc.arg(id)
RETURNING id, name, base_url, credential_ciphertext, credential_key_version, status, created_at, updated_at;

-- name: ClearProviderCredential :one
UPDATE provider
SET credential_ciphertext  = NULL,
    credential_key_version = NULL,
    updated_at             = now()
WHERE id = $1
RETURNING id, name, base_url, credential_ciphertext, credential_key_version, status, created_at, updated_at;

-- name: CreateProviderModel :one
INSERT INTO provider_model (provider_id, upstream_model, protocol, capabilities_json)
VALUES (sqlc.arg(provider_id), sqlc.arg(upstream_model), sqlc.arg(protocol), sqlc.arg(capabilities_json))
RETURNING id, provider_id, upstream_model, protocol, capabilities_json, status, created_at, updated_at;

-- name: GetProviderModelByID :one
SELECT id, provider_id, upstream_model, protocol, capabilities_json, status, created_at, updated_at
FROM provider_model
WHERE id = $1;

-- name: ListProviderModelsByProviderID :many
SELECT id, provider_id, upstream_model, protocol, capabilities_json, status, created_at, updated_at
FROM provider_model
WHERE provider_id = $1
ORDER BY created_at DESC, id DESC;

-- name: UpdateProviderModel :one
UPDATE provider_model
SET upstream_model    = sqlc.arg(upstream_model),
    protocol          = sqlc.arg(protocol),
    capabilities_json = sqlc.arg(capabilities_json),
    status            = sqlc.arg(status),
    updated_at        = now()
WHERE id = sqlc.arg(id)
RETURNING id, provider_id, upstream_model, protocol, capabilities_json, status, created_at, updated_at;

-- name: CreateModelGroup :one
INSERT INTO model_group (name, description, routing_strategy)
VALUES (sqlc.arg(name), sqlc.arg(description), sqlc.arg(routing_strategy))
RETURNING id, name, description, routing_strategy, status, created_at, updated_at;

-- name: GetModelGroupByID :one
SELECT id, name, description, routing_strategy, status, created_at, updated_at
FROM model_group
WHERE id = $1;

-- name: ListModelGroups :many
SELECT id, name, description, routing_strategy, status, created_at, updated_at
FROM model_group
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_plus_one)::int4 OFFSET sqlc.arg(row_offset)::int4;

-- name: UpdateModelGroup :one
UPDATE model_group
SET name             = sqlc.arg(name),
    description      = sqlc.arg(description),
    routing_strategy = sqlc.arg(routing_strategy),
    status           = sqlc.arg(status),
    updated_at       = now()
WHERE id = sqlc.arg(id)
RETURNING id, name, description, routing_strategy, status, created_at, updated_at;

-- name: CreateDownstreamModel :one
INSERT INTO downstream_model (model_group_id, name, display_name, capabilities_json)
VALUES (sqlc.arg(model_group_id), sqlc.arg(name), sqlc.arg(display_name), sqlc.arg(capabilities_json))
RETURNING id, model_group_id, name, display_name, capabilities_json, status, created_at, updated_at;

-- name: GetDownstreamModelByID :one
SELECT d.id, d.model_group_id, mg.name AS model_group_name, d.name, d.display_name,
       d.capabilities_json, d.status, d.created_at, d.updated_at
FROM downstream_model d
JOIN model_group mg ON mg.id = d.model_group_id
WHERE d.id = $1;

-- name: ListDownstreamModelsByGroupID :many
SELECT d.id, d.model_group_id, mg.name AS model_group_name, d.name, d.display_name,
       d.capabilities_json, d.status, d.created_at, d.updated_at
FROM downstream_model d
JOIN model_group mg ON mg.id = d.model_group_id
WHERE d.model_group_id = $1
ORDER BY d.created_at DESC, d.id DESC;

-- name: ListActiveDownstreamModels :many
SELECT d.id, d.model_group_id, mg.name AS model_group_name, d.name, d.display_name,
       d.capabilities_json, d.status, d.created_at, d.updated_at
FROM downstream_model d
JOIN model_group mg ON mg.id = d.model_group_id
WHERE d.status = 'active' AND mg.status = 'active'
ORDER BY d.name ASC;

-- name: GetActiveDownstreamModelByName :one
SELECT d.id, d.model_group_id, mg.name AS model_group_name, d.name, d.display_name,
       d.capabilities_json, d.status, d.created_at, d.updated_at
FROM downstream_model d
JOIN model_group mg ON mg.id = d.model_group_id
WHERE d.name = $1 AND d.status = 'active' AND mg.status = 'active';

-- name: UpdateDownstreamModel :one
UPDATE downstream_model
SET name              = sqlc.arg(name),
    display_name      = sqlc.arg(display_name),
    capabilities_json = sqlc.arg(capabilities_json),
    status            = sqlc.arg(status),
    updated_at        = now()
WHERE id = sqlc.arg(id)
RETURNING id, model_group_id, name, display_name, capabilities_json, status, created_at, updated_at;

-- name: CreateRoute :one
INSERT INTO route (downstream_model_id, provider_model_id, priority, weight, max_concurrency)
VALUES (
    sqlc.arg(downstream_model_id), sqlc.arg(provider_model_id),
    sqlc.arg(priority), sqlc.arg(weight), sqlc.arg(max_concurrency)
)
RETURNING id, downstream_model_id, provider_model_id, priority, weight, max_concurrency, status, created_at, updated_at;

-- name: GetRouteByID :one
SELECT id, downstream_model_id, provider_model_id, priority, weight, max_concurrency, status, created_at, updated_at
FROM route
WHERE id = $1;

-- name: ListRoutesByDownstreamModelID :many
SELECT id, downstream_model_id, provider_model_id, priority, weight, max_concurrency, status, created_at, updated_at
FROM route
WHERE downstream_model_id = $1
ORDER BY priority ASC, created_at ASC, id ASC;

-- name: UpdateRoute :one
UPDATE route
SET priority        = sqlc.arg(priority),
    weight          = sqlc.arg(weight),
    max_concurrency = sqlc.arg(max_concurrency),
    status          = sqlc.arg(status),
    updated_at      = now()
WHERE id = sqlc.arg(id)
RETURNING id, downstream_model_id, provider_model_id, priority, weight, max_concurrency, status, created_at, updated_at;

-- name: CreatePriceVersion :one
INSERT INTO price_version (
    scope, downstream_model_id, provider_model_id, currency,
    input_per_million, output_per_million, cache_read_per_million, cache_write_per_million,
    effective_at
)
VALUES (
    sqlc.arg(scope), sqlc.arg(downstream_model_id), sqlc.arg(provider_model_id), sqlc.arg(currency),
    (sqlc.arg(input_per_million_units)::bigint::numeric / 100000000),
    (sqlc.arg(output_per_million_units)::bigint::numeric / 100000000),
    (sqlc.arg(cache_read_per_million_units)::bigint::numeric / 100000000),
    (sqlc.arg(cache_write_per_million_units)::bigint::numeric / 100000000),
    sqlc.arg(effective_at)
)
RETURNING id, scope, downstream_model_id, provider_model_id, currency,
          ROUND(input_per_million * 100000000)::bigint AS input_per_million_units,
          ROUND(output_per_million * 100000000)::bigint AS output_per_million_units,
          ROUND(cache_read_per_million * 100000000)::bigint AS cache_read_per_million_units,
          ROUND(cache_write_per_million * 100000000)::bigint AS cache_write_per_million_units,
          effective_at, created_at;

-- name: GetPriceVersionByID :one
SELECT id, scope, downstream_model_id, provider_model_id, currency,
       ROUND(input_per_million * 100000000)::bigint AS input_per_million_units,
       ROUND(output_per_million * 100000000)::bigint AS output_per_million_units,
       ROUND(cache_read_per_million * 100000000)::bigint AS cache_read_per_million_units,
       ROUND(cache_write_per_million * 100000000)::bigint AS cache_write_per_million_units,
       effective_at, created_at
FROM price_version
WHERE id = $1;

-- name: ListPriceVersionsByDownstreamModelID :many
SELECT id, scope, downstream_model_id, provider_model_id, currency,
       ROUND(input_per_million * 100000000)::bigint AS input_per_million_units,
       ROUND(output_per_million * 100000000)::bigint AS output_per_million_units,
       ROUND(cache_read_per_million * 100000000)::bigint AS cache_read_per_million_units,
       ROUND(cache_write_per_million * 100000000)::bigint AS cache_write_per_million_units,
       effective_at, created_at
FROM price_version
WHERE scope = 'downstream' AND downstream_model_id = $1::uuid
ORDER BY effective_at DESC, created_at DESC;

-- name: ListPriceVersionsByProviderModelID :many
SELECT id, scope, downstream_model_id, provider_model_id, currency,
       ROUND(input_per_million * 100000000)::bigint AS input_per_million_units,
       ROUND(output_per_million * 100000000)::bigint AS output_per_million_units,
       ROUND(cache_read_per_million * 100000000)::bigint AS cache_read_per_million_units,
       ROUND(cache_write_per_million * 100000000)::bigint AS cache_write_per_million_units,
       effective_at, created_at
FROM price_version
WHERE scope = 'provider' AND provider_model_id = $1::uuid
ORDER BY effective_at DESC, created_at DESC;
