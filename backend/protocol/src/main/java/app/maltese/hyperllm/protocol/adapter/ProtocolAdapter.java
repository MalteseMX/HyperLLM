package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import tools.jackson.core.JsonGenerator;
import tools.jackson.databind.JsonNode;

/**
 * A protocol reader/writer pair.
 */
public interface ProtocolAdapter {

    Protocol protocol();

    IrRequest readRequest(JsonNode wire);

    default IrRequest readRequest(byte[] utf8Body) {
        return readRequest(JsonSupport.parse(utf8Body));
    }

    void writeRequest(IrRequest request, JsonGenerator generator);

    default JsonNode writeRequest(IrRequest request) {
        return JsonSupport.writeToNode(generator -> writeRequest(request, generator));
    }

    IrResponse readResponse(JsonNode wire);

    JsonNode writeResponse(IrResponse response);

    IrError readError(JsonNode wire);

    JsonNode writeError(IrError error);

    ProtocolStreamReader streamReader();

    ProtocolStreamWriter streamWriter(StreamWriteContext context);

    default ProtocolStreamWriter streamWriter(IrRequest request) {
        return streamWriter(StreamWriteContext.from(request));
    }
}
