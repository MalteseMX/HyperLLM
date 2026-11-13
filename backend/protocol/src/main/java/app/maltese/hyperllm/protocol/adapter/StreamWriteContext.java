package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.ir.IrRequest;

/**
 * Lightweight request metadata required by a {@link ProtocolStreamWriter}
 * during SSE response emission, without retaining the full {@link IrRequest}.
 */
public record StreamWriteContext(String model, boolean includeUsage) {

    public StreamWriteContext {
        if (model == null || model.isBlank()) {
            throw new IllegalArgumentException("model must not be blank");
        }
    }

    public static StreamWriteContext from(IrRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("request must not be null");
        }
        return new StreamWriteContext(request.model(), request.includeUsage());
    }
}
