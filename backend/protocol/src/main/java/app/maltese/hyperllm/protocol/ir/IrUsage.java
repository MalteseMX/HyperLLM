package app.maltese.hyperllm.protocol.ir;

/**
 * Canonical token usage.
 */
public record IrUsage(
        int inputTokens,
        int outputTokens,
        int cacheReadTokens,
        int cacheWriteTokens,
        int reasoningTokens,
        UsageSource source
) {

    public IrUsage {
        if (inputTokens < 0 || outputTokens < 0 || cacheReadTokens < 0
                || cacheWriteTokens < 0 || reasoningTokens < 0) {
            throw new IllegalArgumentException("token counts must not be negative");
        }
        if (source == null) {
            throw new IllegalArgumentException("source must not be null");
        }
    }

    public int totalTokens() {
        return inputTokens + outputTokens;
    }

    public static IrUsage empty(UsageSource source) {
        return new IrUsage(0, 0, 0, 0, 0, source);
    }
}
