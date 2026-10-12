package app.maltese.hyperllm.protocol.sse;

/**
 * A single Server-Sent Event.
 */
public record SseEvent(String event, String data, String id, Integer retry) {

    public SseEvent {
        event = event == null || event.isEmpty() ? "message" : event;
        if (data == null) {
            throw new IllegalArgumentException("data must not be null");
        }
        if (retry != null && retry < 0) {
            throw new IllegalArgumentException("retry must not be negative");
        }
    }

    public static SseEvent message(String data) {
        return new SseEvent("message", data, null, null);
    }

    public static SseEvent event(String event, String data) {
        return new SseEvent(event, data, null, null);
    }
}
