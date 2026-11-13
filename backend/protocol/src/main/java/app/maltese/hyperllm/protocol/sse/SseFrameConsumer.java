package app.maltese.hyperllm.protocol.sse;

/**
 * Callback receiving decoded SSE frames as raw UTF-8 byte slices without allocating
 * intermediate {@link SseEvent} or payload {@link String} objects.
 */
@FunctionalInterface
public interface SseFrameConsumer {

    /**
     * Receives one decoded SSE event. The byte slice {@code data[offset .. offset + length)}
     * is valid only for the duration of this invocation and must not be retained.
     */
    void onEvent(String eventName, byte[] data, int offset, int length, String id, Integer retry);
}
