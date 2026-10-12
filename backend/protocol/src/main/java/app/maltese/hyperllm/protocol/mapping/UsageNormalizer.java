package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;

/**
 * Ensures a response always carries usage for billing and observation.
 */
public final class UsageNormalizer {

    private UsageNormalizer() {
    }

    public static IrUsage ensureUsage(
            IrUsage usage,
            IrRequest request,
            IrResponse response
    ) {
        if (usage == null) {
            return UsageEstimator.estimate(request, response);
        }
        if (usage.source() == UsageSource.UPSTREAM) {
            return usage;
        }
        if (usage.inputTokens() > 0
                || usage.outputTokens() > 0
                || usage.cacheReadTokens() > 0
                || usage.cacheWriteTokens() > 0
                || usage.reasoningTokens() > 0) {
            return usage;
        }
        return UsageEstimator.estimate(request, response);
    }
}
