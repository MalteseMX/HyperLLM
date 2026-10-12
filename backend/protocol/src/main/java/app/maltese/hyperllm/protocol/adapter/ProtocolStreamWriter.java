package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.sse.SseEvent;

import java.util.List;

/**
 * Converts one IR stream event into zero or more protocol SSE events.
 */
public interface ProtocolStreamWriter {

    List<SseEvent> write(IrStreamEvent event);
}
