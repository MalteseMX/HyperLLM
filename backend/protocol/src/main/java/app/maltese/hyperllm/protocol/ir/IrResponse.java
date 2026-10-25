package app.maltese.hyperllm.protocol.ir;

import java.util.List;

/**
 * A canonical non-streaming response with ordered content.
 *
 * <p>Adapters must preserve the relative position of every block, including
 * reasoning and tool calls between text runs. Content is never sorted by type.</p>
 */
public record IrResponse(
        String id,
        String model,
        long createdAt,
        List<IrContentBlock> content,
        IrUsage usage,
        IrFinishReason finishReason
) {

    public IrResponse {
        if (id == null || id.isBlank()) {
            throw new IllegalArgumentException("id must not be blank");
        }
        if (model == null || model.isBlank()) {
            throw new IllegalArgumentException("model must not be blank");
        }
        if (content == null) {
            throw new IllegalArgumentException("content must not be null");
        }
        content = List.copyOf(content);
        if (finishReason == null) {
            throw new IllegalArgumentException("finishReason must not be null");
        }
    }

    public IrResponse withId(String newId) {
        return new IrResponse(newId, model, createdAt, content, usage, finishReason);
    }

    public IrResponse withModel(String newModel) {
        return new IrResponse(id, newModel, createdAt, content, usage, finishReason);
    }

    public IrResponse withUsage(IrUsage newUsage) {
        return new IrResponse(id, model, createdAt, content, newUsage, finishReason);
    }
}
