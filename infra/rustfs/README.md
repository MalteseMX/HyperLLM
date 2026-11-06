# RustFS Archive Storage

Local development runs [RustFS](https://rustfs.com/) via `docker-compose.yaml` as an S3-compatible object store for request/response payload archiving.

## Ports & Credentials

- S3 API endpoint: `http://localhost:9000` (ClickHouse native TCP port moved to `9009:9000`)
- Web Console: `http://localhost:9001`
- Default credentials: `RUSTFS_ACCESS_KEY=hyperllm`, `RUSTFS_SECRET_KEY=hyperllm-secret`
- Default bucket: `hyperllm-archive`

## Segment Format & Lifecycle Retention

Gateway instances bundle archived payloads into local disk segment files (default 100 MB or 30 s flush interval) where each record is an independent GZIP-compressed JSON frame. ClickHouse stores `(archive_bucket, archive_key, archive_offset, archive_length)` so Admin payload inspection reads a single record via HTTP `Range: bytes=offset-(offset+length-1)` without downloading the full segment.

On startup, `RustFsArchiveClient.ensureBucketAndLifecycle` creates the bucket (if missing) and configures three S3 Lifecycle expiration rules by prefix:

| Tier | Key Prefix | Retention |
|---|---|---|
| Standard (non-ZDR) | `standard/` | 90 days |
| ZDR (normal) | `zdr/` | 7 days |
| ZDR (risk-flagged, reserved) | `zdr-flagged/` | 30 days |
