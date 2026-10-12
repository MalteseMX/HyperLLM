package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrUsage;

/**
 * Applies gateway-level response normalization.
 */
public final class ResponseNormalizer {

    private ResponseNormalizer() {
    }

    public static IrResponse normalize(
            IrResponse response,
            IrRequest request,
            String downstreamModel
    ) {
        IrUsage usage = UsageNormalizer.ensureUsage(response.usage(), request, response);
        IrResponse normalized = response.withUsage(usage);
        if (downstreamModel != null && !downstreamModel.isBlank()) {
            normalized = normalized.withModel(downstreamModel);
        }
        return normalized;
    }
}
