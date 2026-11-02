package app.maltese.hyperllm.common.event;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.Objects;
import java.util.UUID;

/**
 * Per-request metadata, latency, token usage, and cost log event.
 * Never carries prompt or response body payloads.
 */
public record RequestLogEvent(
        UUID requestId,
        Instant occurredAt,
        UUID workspaceId,
        UUID projectId,
        UUID apiKeyId,
        UUID walletId,
        String inboundProtocol,
        String upstreamProtocol,
        String model,
        UUID providerId,
        String providerModel,
        boolean stream,
        int statusCode,
        String outcome,
        String errorType,
        long ttftMs,
        long durationMs,
        long inputTokens,
        long outputTokens,
        long cacheReadTokens,
        long cacheWriteTokens,
        String usageSource,
        BigDecimal amount,
        String currency
) {

    public static final String OUTCOME_SUCCESS = "success";
    public static final String OUTCOME_ERROR = "error";
    public static final String OUTCOME_CANCELED = "canceled";

    public RequestLogEvent {
        Objects.requireNonNull(requestId, "requestId must not be null");
        Objects.requireNonNull(occurredAt, "occurredAt must not be null");
        Objects.requireNonNull(workspaceId, "workspaceId must not be null");
        Objects.requireNonNull(inboundProtocol, "inboundProtocol must not be null");
        Objects.requireNonNull(model, "model must not be null");
        Objects.requireNonNull(outcome, "outcome must not be null");
        Objects.requireNonNull(amount, "amount must not be null");
        if (ttftMs < 0) {
            ttftMs = 0;
        }
        if (durationMs < 0) {
            durationMs = 0;
        }
        if (inputTokens < 0 || outputTokens < 0 || cacheReadTokens < 0 || cacheWriteTokens < 0) {
            throw new IllegalArgumentException("token counts must not be negative");
        }
    }
}
