package app.maltese.hyperllm.common.clickhouse;

import app.maltese.hyperllm.common.event.RequestLogEvent;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

import java.io.BufferedReader;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStreamReader;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.zip.GZIPOutputStream;

/**
 * Lightweight ClickHouse HTTP client for batching JSONEachRow inserts (with GZIP)
 * and executing parameterized request_log queries across arbitrary time ranges.
 */
public class ClickHouseRequestLogStore {

    private static final String TABLE = "request_log";

    private final String baseUrl;
    private final String database;
    private final String username;
    private final String password;
    private final ObjectMapper objectMapper;
    private final HttpClient http;

    public ClickHouseRequestLogStore(
            String baseUrl,
            String database,
            String username,
            String password,
            ObjectMapper objectMapper
    ) {
        this.baseUrl = trimTrailingSlash(baseUrl);
        this.database = requireIdentifier(database, "database");
        this.username = username == null ? "" : username;
        this.password = password == null ? "" : password;
        this.objectMapper = objectMapper;
        this.http = HttpClient.newBuilder()
                .connectTimeout(Duration.ofSeconds(5))
                .build();
    }

    public void ensureSchema() {
        executeDdl("CREATE DATABASE IF NOT EXISTS " + database);
        executeDdl("""
                CREATE TABLE IF NOT EXISTS %s.%s
                (
                    request_id         UUID,
                    occurred_at        DateTime64(3, 'UTC') CODEC(Delta, ZSTD(1)),
                    workspace_id       UUID,
                    project_id         Nullable(UUID),
                    api_key_id         Nullable(UUID),
                    wallet_id          Nullable(UUID),
                    inbound_protocol   LowCardinality(String),
                    upstream_protocol  LowCardinality(Nullable(String)),
                    model              LowCardinality(String),
                    provider_id        Nullable(UUID),
                    provider_model     LowCardinality(Nullable(String)),
                    stream             UInt8,
                    status_code        UInt16,
                    outcome            LowCardinality(String),
                    error_type         LowCardinality(Nullable(String)),
                    ttft_ms            UInt32 CODEC(T64, ZSTD(1)),
                    duration_ms        UInt32 CODEC(T64, ZSTD(1)),
                    input_tokens       UInt64 CODEC(T64, ZSTD(1)),
                    output_tokens      UInt64 CODEC(T64, ZSTD(1)),
                    cache_read_tokens  UInt64 CODEC(T64, ZSTD(1)),
                    cache_write_tokens UInt64 CODEC(T64, ZSTD(1)),
                    usage_source       LowCardinality(Nullable(String)),
                    amount             Decimal(20, 8),
                    currency           LowCardinality(Nullable(String)),
                    zdr                UInt8 DEFAULT 0,
                    risk_flagged       UInt8 DEFAULT 0,
                    retention_tier     LowCardinality(String) DEFAULT 'standard',
                    archive_bucket     LowCardinality(Nullable(String)),
                    archive_key        Nullable(String),
                    archive_offset     UInt64 DEFAULT 0,
                    archive_length     UInt32 DEFAULT 0,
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
                SETTINGS index_granularity = 8192
                """.formatted(database, TABLE));
        executeDdl("""
                ALTER TABLE %s.%s
                    ADD COLUMN IF NOT EXISTS zdr UInt8 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS risk_flagged UInt8 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS retention_tier LowCardinality(String) DEFAULT 'standard',
                    ADD COLUMN IF NOT EXISTS archive_bucket LowCardinality(Nullable(String)),
                    ADD COLUMN IF NOT EXISTS archive_key Nullable(String),
                    ADD COLUMN IF NOT EXISTS archive_offset UInt64 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS archive_length UInt32 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS archive_record_offset UInt32 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS archive_record_length UInt32 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS request_archive_key Nullable(String),
                    ADD COLUMN IF NOT EXISTS request_archive_offset UInt64 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS request_archive_length UInt32 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS request_archive_record_offset UInt32 DEFAULT 0,
                    ADD COLUMN IF NOT EXISTS request_archive_record_length UInt32 DEFAULT 0
                """.formatted(database, TABLE));
    }

    public void insertBatch(List<RequestLogEvent> events) {
        if (events == null || events.isEmpty()) {
            return;
        }
        byte[] gzippedBody = encodeGzipJsonEachRow(events);
        Map<String, String> params = new LinkedHashMap<>();
        params.put("database", database);
        params.put("date_time_input_format", "best_effort");
        params.put("query", "INSERT INTO " + database + "." + TABLE + " FORMAT JSONEachRow");

        HttpRequest request = requestBuilder(buildUri(params))
                .header("Content-Type", "application/x-ndjson; charset=utf-8")
                .header("Content-Encoding", "gzip")
                .timeout(Duration.ofSeconds(30))
                .POST(HttpRequest.BodyPublishers.ofByteArray(gzippedBody))
                .build();

        HttpResponse<String> response = send(request);
        if (response.statusCode() < 200 || response.statusCode() >= 300) {
            throw new IllegalStateException("ClickHouse batch insert failed ("
                    + response.statusCode() + "): " + response.body());
        }
    }

    public RequestLogPage query(RequestLogQuery q) {
        StringBuilder sql = new StringBuilder();
        sql.append("""
                SELECT
                    request_id,
                    occurred_at,
                    workspace_id,
                    project_id,
                    api_key_id,
                    wallet_id,
                    inbound_protocol,
                    upstream_protocol,
                    model,
                    provider_id,
                    provider_model,
                    stream,
                    status_code,
                    outcome,
                    error_type,
                    ttft_ms,
                    duration_ms,
                    input_tokens,
                    output_tokens,
                    cache_read_tokens,
                    cache_write_tokens,
                    usage_source,
                    amount,
                    currency,
                    zdr,
                    risk_flagged,
                    retention_tier,
                    archive_bucket,
                    archive_key,
                    archive_offset,
                    archive_length,
                    archive_record_offset,
                    archive_record_length,
                    request_archive_key,
                    request_archive_offset,
                    request_archive_length,
                    request_archive_record_offset,
                    request_archive_record_length
                FROM %s.%s
                WHERE workspace_id = {workspace_id:UUID}
                """.formatted(database, TABLE));

        Map<String, String> params = new LinkedHashMap<>();
        params.put("database", database);
        params.put("date_time_input_format", "best_effort");
        params.put("date_time_output_format", "iso");
        params.put("output_format_json_quote_decimals", "1");
        params.put("param_workspace_id", q.workspaceId().toString());

        if (q.from() != null) {
            sql.append(" AND occurred_at >= parseDateTime64BestEffort({from_ts:String}, 3, 'UTC')");
            params.put("param_from_ts", q.from().toString());
        }
        if (q.to() != null) {
            sql.append(" AND occurred_at <= parseDateTime64BestEffort({to_ts:String}, 3, 'UTC')");
            params.put("param_to_ts", q.to().toString());
        }
        if (q.model() != null && !q.model().isBlank()) {
            sql.append(" AND model = {model:String}");
            params.put("param_model", q.model().trim());
        }
        if (q.outcome() != null && !q.outcome().isBlank()) {
            sql.append(" AND outcome = {outcome:String}");
            params.put("param_outcome", q.outcome().trim());
        }
        if (q.projectId() != null) {
            sql.append(" AND project_id = {project_id:UUID}");
            params.put("param_project_id", q.projectId().toString());
        }

        // Fetch limit + 1 to detect hasMore without running an expensive COUNT(*) across billions of rows.
        sql.append(" ORDER BY occurred_at DESC, request_id DESC");
        sql.append(" LIMIT {limit:UInt32} OFFSET {offset:UInt32}");
        sql.append(" FORMAT JSONEachRow");
        params.put("param_limit", Integer.toString(q.limit() + 1));
        params.put("param_offset", Integer.toString(q.offset()));

        HttpRequest request = requestBuilder(buildUri(params))
                .header("Content-Type", "text/plain; charset=utf-8")
                .timeout(Duration.ofSeconds(15))
                .POST(HttpRequest.BodyPublishers.ofString(sql.toString(), StandardCharsets.UTF_8))
                .build();

        HttpResponse<java.io.InputStream> response = sendStream(request);
        if (response.statusCode() < 200 || response.statusCode() >= 300) {
            String errBody = readAll(response.body());
            throw new IllegalStateException("ClickHouse query failed ("
                    + response.statusCode() + "): " + errBody);
        }

        List<RequestLogEvent> rows = new ArrayList<>(q.limit() + 1);
        try (BufferedReader reader = new BufferedReader(
                new InputStreamReader(response.body(), StandardCharsets.UTF_8))) {
            String line;
            while ((line = reader.readLine()) != null) {
                if (line.isBlank()) {
                    continue;
                }
                rows.add(decodeRow(line));
            }
        } catch (IOException e) {
            throw new IllegalStateException("Failed to read ClickHouse response stream", e);
        }

        boolean hasMore = rows.size() > q.limit();
        List<RequestLogEvent> pageItems = hasMore ? List.copyOf(rows.subList(0, q.limit())) : List.copyOf(rows);
        return new RequestLogPage(pageItems, q.limit(), q.offset(), hasMore);
    }

    public Optional<RequestLogEvent> findByRequestId(UUID workspaceId, UUID requestId) {
        String sql = """
                SELECT
                    request_id,
                    occurred_at,
                    workspace_id,
                    project_id,
                    api_key_id,
                    wallet_id,
                    inbound_protocol,
                    upstream_protocol,
                    model,
                    provider_id,
                    provider_model,
                    stream,
                    status_code,
                    outcome,
                    error_type,
                    ttft_ms,
                    duration_ms,
                    input_tokens,
                    output_tokens,
                    cache_read_tokens,
                    cache_write_tokens,
                    usage_source,
                    amount,
                    currency,
                    zdr,
                    risk_flagged,
                    retention_tier,
                    archive_bucket,
                    archive_key,
                    archive_offset,
                    archive_length,
                    archive_record_offset,
                    archive_record_length,
                    request_archive_key,
                    request_archive_offset,
                    request_archive_length,
                    request_archive_record_offset,
                    request_archive_record_length
                FROM %s.%s
                WHERE workspace_id = {workspace_id:UUID}
                  AND request_id = {request_id:UUID}
                ORDER BY occurred_at DESC
                LIMIT 1
                FORMAT JSONEachRow
                """.formatted(database, TABLE);

        Map<String, String> params = new LinkedHashMap<>();
        params.put("database", database);
        params.put("date_time_output_format", "iso");
        params.put("output_format_json_quote_decimals", "1");
        params.put("param_workspace_id", workspaceId.toString());
        params.put("param_request_id", requestId.toString());

        HttpRequest request = requestBuilder(buildUri(params))
                .header("Content-Type", "text/plain; charset=utf-8")
                .timeout(Duration.ofSeconds(15))
                .POST(HttpRequest.BodyPublishers.ofString(sql, StandardCharsets.UTF_8))
                .build();

        HttpResponse<java.io.InputStream> response = sendStream(request);
        if (response.statusCode() < 200 || response.statusCode() >= 300) {
            String errBody = readAll(response.body());
            throw new IllegalStateException("ClickHouse lookup failed ("
                    + response.statusCode() + "): " + errBody);
        }

        try (BufferedReader reader = new BufferedReader(
                new InputStreamReader(response.body(), StandardCharsets.UTF_8))) {
            String line;
            while ((line = reader.readLine()) != null) {
                if (!line.isBlank()) {
                    return Optional.of(decodeRow(line));
                }
            }
            return Optional.empty();
        } catch (IOException e) {
            throw new IllegalStateException("Failed to read ClickHouse lookup response", e);
        }
    }

    private void executeDdl(String sql) {
        HttpRequest request = requestBuilder(URI.create(baseUrl + "/"))
                .header("Content-Type", "text/plain; charset=utf-8")
                .timeout(Duration.ofSeconds(15))
                .POST(HttpRequest.BodyPublishers.ofString(sql, StandardCharsets.UTF_8))
                .build();
        HttpResponse<String> response = send(request);
        if (response.statusCode() < 200 || response.statusCode() >= 300) {
            throw new IllegalStateException("ClickHouse DDL failed ("
                    + response.statusCode() + "): " + response.body());
        }
    }

    private byte[] encodeGzipJsonEachRow(List<RequestLogEvent> events) {
        try (ByteArrayOutputStream baos = new ByteArrayOutputStream(events.size() * 256);
             GZIPOutputStream gzip = new GZIPOutputStream(baos)) {
            for (RequestLogEvent e : events) {
                ObjectNode row = objectMapper.createObjectNode();
                row.put("request_id", e.requestId().toString());
                row.put("occurred_at", e.occurredAt().toString());
                row.put("workspace_id", e.workspaceId().toString());
                putNullableUuid(row, "project_id", e.projectId());
                putNullableUuid(row, "api_key_id", e.apiKeyId());
                putNullableUuid(row, "wallet_id", e.walletId());
                row.put("inbound_protocol", e.inboundProtocol());
                putNullableString(row, "upstream_protocol", e.upstreamProtocol());
                row.put("model", e.model());
                putNullableUuid(row, "provider_id", e.providerId());
                putNullableString(row, "provider_model", e.providerModel());
                row.put("stream", e.stream() ? 1 : 0);
                row.put("status_code", e.statusCode());
                row.put("outcome", e.outcome());
                putNullableString(row, "error_type", e.errorType());
                row.put("ttft_ms", e.ttftMs());
                row.put("duration_ms", e.durationMs());
                row.put("input_tokens", e.inputTokens());
                row.put("output_tokens", e.outputTokens());
                row.put("cache_read_tokens", e.cacheReadTokens());
                row.put("cache_write_tokens", e.cacheWriteTokens());
                putNullableString(row, "usage_source", e.usageSource());
                row.put("amount", e.amount().toPlainString());
                putNullableString(row, "currency", e.currency());
                row.put("zdr", e.zdr() ? 1 : 0);
                row.put("risk_flagged", e.riskFlagged() ? 1 : 0);
                row.put("retention_tier", e.retentionTier());
                putNullableString(row, "archive_bucket", e.archiveBucket());
                putNullableString(row, "archive_key", e.archiveKey());
                row.put("archive_offset", e.archiveOffset());
                row.put("archive_length", e.archiveLength());
                row.put("archive_record_offset", e.archiveRecordOffset());
                row.put("archive_record_length", e.archiveRecordLength());
                putNullableString(row, "request_archive_key", e.requestArchiveKey());
                row.put("request_archive_offset", e.requestArchiveOffset());
                row.put("request_archive_length", e.requestArchiveLength());
                row.put("request_archive_record_offset", e.requestArchiveRecordOffset());
                row.put("request_archive_record_length", e.requestArchiveRecordLength());

                gzip.write(objectMapper.writeValueAsBytes(row));
                gzip.write('\n');
            }
            gzip.finish();
            return baos.toByteArray();
        } catch (IOException e) {
            throw new IllegalStateException("Failed to encode ClickHouse batch", e);
        }
    }

    private RequestLogEvent decodeRow(String line) {
        JsonNode node = objectMapper.readTree(line);
        return new RequestLogEvent(
                UUID.fromString(node.get("request_id").asString()),
                Instant.parse(node.get("occurred_at").asString()),
                UUID.fromString(node.get("workspace_id").asString()),
                nullableUuid(node.get("project_id")),
                nullableUuid(node.get("api_key_id")),
                nullableUuid(node.get("wallet_id")),
                node.get("inbound_protocol").asString(),
                nullableString(node.get("upstream_protocol")),
                node.get("model").asString(),
                nullableUuid(node.get("provider_id")),
                nullableString(node.get("provider_model")),
                node.get("stream").asInt() != 0,
                node.get("status_code").asInt(),
                node.get("outcome").asString(),
                nullableString(node.get("error_type")),
                node.get("ttft_ms").asLong(),
                node.get("duration_ms").asLong(),
                node.get("input_tokens").asLong(),
                node.get("output_tokens").asLong(),
                node.get("cache_read_tokens").asLong(),
                node.get("cache_write_tokens").asLong(),
                nullableString(node.get("usage_source")),
                new BigDecimal(node.get("amount").asString()).setScale(8, RoundingMode.HALF_UP),
                nullableString(node.get("currency")),
                intFlag(node.get("zdr")),
                intFlag(node.get("risk_flagged")),
                nullableString(node.get("retention_tier")),
                nullableString(node.get("archive_bucket")),
                nullableString(node.get("archive_key")),
                longOrZero(node.get("archive_offset")),
                intOrZero(node.get("archive_length")),
                intOrZero(node.get("archive_record_offset")),
                intOrZero(node.get("archive_record_length")),
                nullableString(node.get("request_archive_key")),
                longOrZero(node.get("request_archive_offset")),
                intOrZero(node.get("request_archive_length")),
                intOrZero(node.get("request_archive_record_offset")),
                intOrZero(node.get("request_archive_record_length")));
    }

    private static boolean intFlag(JsonNode node) {
        return node != null && !node.isNull() && node.asInt() != 0;
    }

    private static long longOrZero(JsonNode node) {
        return node == null || node.isNull() ? 0L : node.asLong();
    }

    private static int intOrZero(JsonNode node) {
        return node == null || node.isNull() ? 0 : node.asInt();
    }

    private HttpRequest.Builder requestBuilder(URI uri) {
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri);
        if (!username.isEmpty()) {
            builder.header("X-ClickHouse-User", username);
        }
        if (!password.isEmpty()) {
            builder.header("X-ClickHouse-Key", password);
        }
        return builder;
    }

    private URI buildUri(Map<String, String> params) {
        StringBuilder sb = new StringBuilder(baseUrl).append("/?");
        boolean first = true;
        for (Map.Entry<String, String> entry : params.entrySet()) {
            if (!first) {
                sb.append('&');
            }
            first = false;
            sb.append(URLEncoder.encode(entry.getKey(), StandardCharsets.UTF_8));
            sb.append('=');
            sb.append(URLEncoder.encode(entry.getValue(), StandardCharsets.UTF_8));
        }
        return URI.create(sb.toString());
    }

    private HttpResponse<String> send(HttpRequest request) {
        try {
            return http.send(request, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        } catch (IOException e) {
            throw new IllegalStateException("ClickHouse HTTP call failed: " + e.getMessage(), e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("ClickHouse HTTP call interrupted", e);
        }
    }

    private HttpResponse<java.io.InputStream> sendStream(HttpRequest request) {
        try {
            return http.send(request, HttpResponse.BodyHandlers.ofInputStream());
        } catch (IOException e) {
            throw new IllegalStateException("ClickHouse HTTP query failed: " + e.getMessage(), e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("ClickHouse HTTP query interrupted", e);
        }
    }

    private static String readAll(java.io.InputStream in) {
        try (in) {
            return new String(in.readAllBytes(), StandardCharsets.UTF_8);
        } catch (IOException e) {
            return e.getMessage();
        }
    }

    private static void putNullableUuid(ObjectNode row, String field, UUID value) {
        if (value == null) {
            row.putNull(field);
        } else {
            row.put(field, value.toString());
        }
    }

    private static void putNullableString(ObjectNode row, String field, String value) {
        if (value == null) {
            row.putNull(field);
        } else {
            row.put(field, value);
        }
    }

    private static UUID nullableUuid(JsonNode node) {
        if (node == null || node.isNull()) {
            return null;
        }
        String text = node.asString();
        return text == null || text.isBlank() ? null : UUID.fromString(text);
    }

    private static String nullableString(JsonNode node) {
        if (node == null || node.isNull()) {
            return null;
        }
        return node.asString();
    }

    private static String trimTrailingSlash(String value) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException("ClickHouse baseUrl must not be blank");
        }
        return value.endsWith("/") ? value.substring(0, value.length() - 1) : value;
    }

    private static String requireIdentifier(String value, String name) {
        if (value == null || !value.matches("[A-Za-z_][A-Za-z0-9_]*")) {
            throw new IllegalArgumentException("Invalid ClickHouse " + name + ": " + value);
        }
        return value;
    }
}
