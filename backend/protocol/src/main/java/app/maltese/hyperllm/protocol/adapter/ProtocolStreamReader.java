package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.sse.SseEvent;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;

/**
 * Converts one protocol SSE event into zero or more IR stream events.
 */
public interface ProtocolStreamReader {

    /**
     * Streams IR events decoded from a raw UTF-8 SSE {@code data} payload slice.
     */
    void read(byte[] utf8Data, int offset, int length, Consumer<IrStreamEvent> sink);

    default List<IrStreamEvent> read(SseEvent event) {
        if (event == null) {
            throw new IllegalArgumentException("event must not be null");
        }
        byte[] bytes = event.data().getBytes(StandardCharsets.UTF_8);
        List<IrStreamEvent> events = new ArrayList<>(2);
        read(bytes, 0, bytes.length, events::add);
        return events;
    }

    static boolean isDoneSentinel(byte[] data, int offset, int length) {
        return length == 6
                && data[offset] == '['
                && data[offset + 1] == 'D'
                && data[offset + 2] == 'O'
                && data[offset + 3] == 'N'
                && data[offset + 4] == 'E'
                && data[offset + 5] == ']';
    }
}
