package app.maltese.hyperllm.common.event;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.Objects;
import java.util.UUID;

/**
 * Settlement event published directly to Kafka by the gateway after a request
 * completes. Consumed by the billing worker to aggregate wallet balance updates
 * in PostgreSQL and available for future log sinks.
 */
public record BillingSettlementEvent(
        UUID requestId,
        UUID walletId,
        UUID workspaceId,
        UUID priceVersionId,
        long inputTokens,
        long outputTokens,
        long cacheReadTokens,
        long cacheWriteTokens,
        String usageSource,
        BigDecimal heldAmount,
        BigDecimal amount,
        Instant occurredAt
) {

    public BillingSettlementEvent {
        Objects.requireNonNull(requestId, "requestId must not be null");
        Objects.requireNonNull(walletId, "walletId must not be null");
        Objects.requireNonNull(workspaceId, "workspaceId must not be null");
        Objects.requireNonNull(priceVersionId, "priceVersionId must not be null");
        Objects.requireNonNull(usageSource, "usageSource must not be null");
        Objects.requireNonNull(heldAmount, "heldAmount must not be null");
        Objects.requireNonNull(amount, "amount must not be null");
        Objects.requireNonNull(occurredAt, "occurredAt must not be null");
        if (inputTokens < 0 || outputTokens < 0 || cacheReadTokens < 0 || cacheWriteTokens < 0) {
            throw new IllegalArgumentException("token counts must not be negative");
        }
        if (heldAmount.signum() < 0 || amount.signum() < 0) {
            throw new IllegalArgumentException("amounts must not be negative");
        }
    }
}
