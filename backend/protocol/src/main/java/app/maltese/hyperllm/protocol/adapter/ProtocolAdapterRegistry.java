package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.adapter.anthropic.AnthropicMessagesAdapter;
import app.maltese.hyperllm.protocol.adapter.openai.OpenAiChatAdapter;
import app.maltese.hyperllm.protocol.adapter.openai.OpenAiResponsesAdapter;
import app.maltese.hyperllm.protocol.capability.Protocol;

import java.util.EnumMap;
import java.util.List;
import java.util.Map;

/**
 * Registry of protocol adapters keyed by wire protocol.
 */
public final class ProtocolAdapterRegistry {

    private final Map<Protocol, ProtocolAdapter> adapters;

    public ProtocolAdapterRegistry(List<ProtocolAdapter> adapters) {
        if (adapters == null) {
            throw new IllegalArgumentException("adapters must not be null");
        }
        EnumMap<Protocol, ProtocolAdapter> copy = new EnumMap<>(Protocol.class);
        for (ProtocolAdapter adapter : adapters) {
            if (copy.put(adapter.protocol(), adapter) != null) {
                throw new IllegalArgumentException(
                        "duplicate adapter for " + adapter.protocol());
            }
        }
        this.adapters = Map.copyOf(copy);
    }

    public static ProtocolAdapterRegistry defaults() {
        return new ProtocolAdapterRegistry(List.of(
                new AnthropicMessagesAdapter(),
                new OpenAiChatAdapter(),
                new OpenAiResponsesAdapter()));
    }

    public ProtocolAdapter get(Protocol protocol) {
        ProtocolAdapter adapter = adapters.get(protocol);
        if (adapter == null) {
            throw new IllegalArgumentException("no adapter registered for " + protocol);
        }
        return adapter;
    }
}
