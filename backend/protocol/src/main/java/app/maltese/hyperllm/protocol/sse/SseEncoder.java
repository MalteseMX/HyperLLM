package app.maltese.hyperllm.protocol.sse;

import java.nio.charset.StandardCharsets;

/**
 * Formats an {@link SseEvent} as a single SSE frame.
 */
public final class SseEncoder {

    private SseEncoder() {
    }

    public static String format(SseEvent event) {
        if (event == null) {
            throw new IllegalArgumentException("event must not be null");
        }
        StringBuilder out = new StringBuilder();
        if (event.id() != null) {
            out.append("id: ").append(event.id()).append('\n');
        }
        if (event.retry() != null) {
            out.append("retry: ").append(event.retry()).append('\n');
        }
        if (!"message".equals(event.event())) {
            out.append("event: ").append(event.event()).append('\n');
        }
        String[] dataLines = event.data().split("\n", -1);
        for (String line : dataLines) {
            if (line.isEmpty()) {
                out.append("data:\n");
            } else {
                out.append("data: ").append(line).append('\n');
            }
        }
        out.append('\n');
        return out.toString();
    }

    public static byte[] encode(SseEvent event) {
        return format(event).getBytes(StandardCharsets.UTF_8);
    }
}
