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
