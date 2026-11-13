package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamReader;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamWriter;
import app.maltese.hyperllm.protocol.adapter.StreamWriteContext;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import tools.jackson.databind.JsonNode;

/**
 * Converts wire requests and responses through the canonical IR.
 */
public final class CrossProtocolConverter {

    private final ProtocolAdapterRegistry registry;

    public CrossProtocolConverter() {
        this(ProtocolAdapterRegistry.defaults());
    }

    public CrossProtocolConverter(ProtocolAdapterRegistry registry) {
        if (registry == null) {
            throw new IllegalArgumentException("registry must not be null");
        }
        this.registry = registry;
    }

    public IrRequest readRequest(JsonNode wire, Protocol source) {
        return registry.get(source).readRequest(wire);
    }

    public JsonNode convertRequest(JsonNode wire, Protocol source, Protocol target) {
        IrRequest request = readRequest(wire, source);
        return registry.get(target).writeRequest(request);
    }

    public IrResponse readResponse(JsonNode wire, Protocol source) {
        return registry.get(source).readResponse(wire);
    }

    public JsonNode convertResponse(
            JsonNode wire,
            Protocol source,
            Protocol target,
            IrRequest request,
            String downstreamModel
    ) {
        IrResponse response = readResponse(wire, source);
        String generatedId = source == target ? null : ProtocolIds.generate(target);
        IrResponse normalized = ResponseNormalizer.normalize(
                response, request, downstreamModel, generatedId);
        return registry.get(target).writeResponse(normalized);
    }

    public JsonNode convertResponse(
            JsonNode wire,
            Protocol source,
            Protocol target,
            String downstreamModel
    ) {
        return convertResponse(wire, source, target, null, downstreamModel);
    }

    public ProtocolStreamReader streamReader(Protocol source) {
        return registry.get(source).streamReader();
    }

    public ProtocolStreamWriter streamWriter(Protocol target, StreamWriteContext context) {
        return registry.get(target).streamWriter(context);
    }

    public ProtocolStreamWriter streamWriter(Protocol target, IrRequest request) {
        return registry.get(target).streamWriter(request);
    }
}
