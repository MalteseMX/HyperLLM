package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import tools.jackson.databind.JsonNode;

/**
 * A protocol reader/writer pair.
 */
public interface ProtocolAdapter {

    Protocol protocol();

    IrRequest readRequest(JsonNode wire);

    JsonNode writeRequest(IrRequest request);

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
