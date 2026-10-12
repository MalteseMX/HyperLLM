package app.maltese.hyperllm.protocol.ir;

import java.util.List;

/**
 * A canonical IR request.
 *
 * <p>{@code includeUsage} records whether the downstream client asked for
 * usage. Upstream requests that require an explicit usage flag are forced on
 * by their adapter; downstream writers strip usage when this flag is false.</p>
 */
public record IrRequest(
        String model,
        List<IrMessage> messages,
        boolean stream,
        boolean includeUsage,
        Integer maxTokens,
        Double temperature,
        Double topP,
        List<String> stop,
        List<IrTool> tools,
        IrToolChoice toolChoice,
        Boolean parallelToolCalls,
        IrState state
) {

    public IrRequest {
        if (model == null || model.isBlank()) {
            throw new IllegalArgumentException("model must not be blank");
        }
        if (messages == null) {
            throw new IllegalArgumentException("messages must not be null");
        }
        messages = List.copyOf(messages);
        stop = stop == null ? List.of() : List.copyOf(stop);
        tools = tools == null ? List.of() : List.copyOf(tools);
        toolChoice = toolChoice == null ? IrToolChoice.auto() : toolChoice;
        state = state == null ? IrState.none() : state;
        if (maxTokens != null && maxTokens <= 0) {
            throw new IllegalArgumentException("maxTokens must be positive");
        }
        if (temperature != null && temperature < 0) {
            throw new IllegalArgumentException("temperature must not be negative");
        }
        if (topP != null && (topP < 0 || topP > 1)) {
            throw new IllegalArgumentException("topP must be between 0 and 1");
        }
        if (tools.isEmpty() && !(toolChoice instanceof IrToolChoice.Auto)) {
            throw new IllegalArgumentException("toolChoice requires at least one tool");
        }
    }

    public IrRequest(
            String model,
            List<IrMessage> messages,
            boolean stream,
            boolean includeUsage,
            Integer maxTokens,
            Double temperature,
            Double topP,
            List<String> stop,
            List<IrTool> tools,
            IrToolChoice toolChoice,
            Boolean parallelToolCalls
    ) {
        this(model, messages, stream, includeUsage, maxTokens, temperature, topP, stop,
                tools, toolChoice, parallelToolCalls, IrState.none());
    }

    public IrRequest(
            String model,
            List<IrMessage> messages,
            boolean stream,
            boolean includeUsage,
            Integer maxTokens,
            Double temperature,
            Double topP,
            List<String> stop
    ) {
        this(model, messages, stream, includeUsage, maxTokens, temperature, topP, stop,
                List.of(), IrToolChoice.auto(), null, IrState.none());
    }
}
