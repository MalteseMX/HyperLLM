package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.sse.SseEvent;

import java.util.List;

/**
 * Converts one protocol SSE event into zero or more IR stream events.
 */
public interface ProtocolStreamReader {

    List<IrStreamEvent> read(SseEvent event);
}
