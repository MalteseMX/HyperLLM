-- name: LookupGatewayAuthByKeyHash :one
SELECT ak.id AS api_key_id,
       ak.workspace_id,
       ak.project_id,
       w.id AS wallet_id,
       w.currency,
       ak.status AS api_key_status,
       p.status AS project_status,
       ws.status AS workspace_status,
       w.status AS wallet_status,
       ak.expires_at,
       ws.zdr_enabled
FROM api_key ak
JOIN project p ON p.id = ak.project_id AND p.workspace_id = ak.workspace_id
JOIN workspace ws ON ws.id = ak.workspace_id
JOIN wallet w ON w.workspace_id = ak.workspace_id
WHERE ak.key_hash = $1;

-- name: ListSnapshotDownstreamModels :many
SELECT d.id,
       d.name,
       mg.routing_strategy,
       d.capabilities_json
FROM downstream_model d
JOIN model_group mg ON mg.id = d.model_group_id
WHERE d.status = 'active' AND mg.status = 'active'
ORDER BY d.name ASC;

-- name: ListSnapshotRoutes :many
SELECT r.id AS route_id,
       r.downstream_model_id,
       r.provider_model_id,
       r.priority,
       r.weight,
       r.max_concurrency,
       pm.upstream_model,
       pm.protocol,
       pm.capabilities_json AS provider_model_capabilities_json,
       pr.id AS provider_id,
       pr.base_url,
       pr.credential_ciphertext,
       pr.credential_key_version
FROM route r
JOIN downstream_model dm ON dm.id = r.downstream_model_id
JOIN model_group mg ON mg.id = dm.model_group_id
JOIN provider_model pm ON pm.id = r.provider_model_id
JOIN provider pr ON pr.id = pm.provider_id
WHERE r.status = 'active'
  AND dm.status = 'active'
  AND mg.status = 'active'
  AND pm.status = 'active'
  AND pr.status = 'active'
ORDER BY r.downstream_model_id, r.priority ASC, r.created_at ASC, r.id ASC;

-- name: ListEffectiveDownstreamPrices :many
SELECT DISTINCT ON (downstream_model_id)
       id,
       downstream_model_id,
       currency,
       ROUND(input_per_million * 100000000)::bigint AS input_per_million_units,
       ROUND(output_per_million * 100000000)::bigint AS output_per_million_units,
       ROUND(cache_read_per_million * 100000000)::bigint AS cache_read_per_million_units,
       ROUND(cache_write_per_million * 100000000)::bigint AS cache_write_per_million_units,
       effective_at,
       created_at
FROM price_version
WHERE scope = 'downstream'
  AND downstream_model_id IS NOT NULL
  AND effective_at <= now()
ORDER BY downstream_model_id, effective_at DESC, created_at DESC;

-- name: ListEffectiveProviderPrices :many
SELECT DISTINCT ON (provider_model_id)
       id,
       provider_model_id,
       currency,
       ROUND(input_per_million * 100000000)::bigint AS input_per_million_units,
       ROUND(output_per_million * 100000000)::bigint AS output_per_million_units,
       ROUND(cache_read_per_million * 100000000)::bigint AS cache_read_per_million_units,
       ROUND(cache_write_per_million * 100000000)::bigint AS cache_write_per_million_units,
       effective_at,
       created_at
FROM price_version
WHERE scope = 'provider'
  AND provider_model_id IS NOT NULL
  AND effective_at <= now()
ORDER BY provider_model_id, effective_at DESC, created_at DESC;
