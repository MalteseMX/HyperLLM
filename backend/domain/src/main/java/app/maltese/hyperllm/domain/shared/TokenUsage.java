package app.maltese.hyperllm.domain.shared;

/**
 * Normalized, non-overlapping token usage used for billing.
 *
 * <p>The protocol layer decides how upstream token counters map into these
 * four buckets. This type only enforces non-negative values.
 */
public record TokenUsage(
        long inputTokens,
        long outputTokens,
        long cacheReadTokens,
        long cacheWriteTokens
) {

    public TokenUsage {
        DomainPreconditions.requireNonNegative(inputTokens, "inputTokens");
        DomainPreconditions.requireNonNegative(outputTokens, "outputTokens");
        DomainPreconditions.requireNonNegative(cacheReadTokens, "cacheReadTokens");
        DomainPreconditions.requireNonNegative(cacheWriteTokens, "cacheWriteTokens");
    }

    public static TokenUsage empty() {
        return new TokenUsage(0, 0, 0, 0);
    }
}
