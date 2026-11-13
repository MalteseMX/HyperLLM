package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.sse.SseDecoder;
import app.maltese.hyperllm.protocol.sse.SseEvent;

import java.io.ByteArrayOutputStream;
import java.io.OutputStream;
import java.util.List;

/**
 * Converts one IR stream event into zero or more protocol SSE events.
 */
public interface ProtocolStreamWriter {

    /**
     * Writes zero or more UTF-8 SSE frames for {@code event} directly into {@code sseOut}.
     */
    void writeTo(IrStreamEvent event, OutputStream sseOut);

    default List<SseEvent> write(IrStreamEvent event) {
        ByteArrayOutputStream out = new ByteArrayOutputStream(256);
        writeTo(event, out);
        if (out.size() == 0) {
            return List.of();
        }
        SseDecoder decoder = new SseDecoder();
        return decoder.feed(out.toByteArray());
    }
}
