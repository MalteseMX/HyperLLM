package app.maltese.hyperllm.common.clickhouse;

import java.time.Instant;
import java.util.Objects;
import java.util.UUID;

public record RequestLogQuery(
        UUID workspaceId,
        Instant from,
        Instant to,
        String model,
        String outcome,
        UUID projectId,
        int limit,
        int offset
) {

    public static final int DEFAULT_LIMIT = 50;
    public static final int MAX_LIMIT = 200;

    public RequestLogQuery {
        Objects.requireNonNull(workspaceId, "workspaceId must not be null");
        if (limit < 1 || limit > MAX_LIMIT) {
            throw new IllegalArgumentException("limit must be between 1 and " + MAX_LIMIT);
        }
        if (offset < 0) {
            throw new IllegalArgumentException("offset must not be negative");
        }
        if (from != null && to != null && from.isAfter(to)) {
            throw new IllegalArgumentException("from must not be after to");
        }
    }
}
