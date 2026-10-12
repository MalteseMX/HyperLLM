package app.maltese.hyperllm.protocol.ir;

import tools.jackson.databind.JsonNode;

/**
 * A canonical tool definition.
 *
 * @param strict optional provider strictness flag
 */
public record IrTool(
        String name,
        String description,
        JsonNode inputSchema,
        Boolean strict
) {

    public IrTool {
        if (name == null || name.isBlank()) {
            throw new IllegalArgumentException("name must not be blank");
        }
        if (inputSchema == null || !inputSchema.isObject()) {
            throw new IllegalArgumentException("inputSchema must be a JSON object");
        }
    }
}
