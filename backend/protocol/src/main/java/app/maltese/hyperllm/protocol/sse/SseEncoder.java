package app.maltese.hyperllm.protocol.sse;

import app.maltese.hyperllm.protocol.error.ProtocolException;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;

/**
 * Formats an {@link SseEvent} as a single SSE frame.
 */
public final class SseEncoder {

    private static final byte[] ID_PREFIX = "id: ".getBytes(StandardCharsets.US_ASCII);
    private static final byte[] RETRY_PREFIX = "retry: ".getBytes(StandardCharsets.US_ASCII);
    private static final byte[] EVENT_PREFIX = "event: ".getBytes(StandardCharsets.US_ASCII);
    private static final byte[] DATA_PREFIX = "data: ".getBytes(StandardCharsets.US_ASCII);
    private static final byte[] EMPTY_DATA_LINE = "data:\n".getBytes(StandardCharsets.US_ASCII);

    private SseEncoder() {
    }

    public static String format(SseEvent event) {
        if (event == null) {
            throw new IllegalArgumentException("event must not be null");
        }
        String data = event.data();
        StringBuilder out = new StringBuilder(data.length() + 48);
        if (event.id() != null) {
            out.append("id: ").append(event.id()).append('\n');
        }
        if (event.retry() != null) {
            out.append("retry: ").append(event.retry()).append('\n');
        }
        if (!"message".equals(event.event())) {
            out.append("event: ").append(event.event()).append('\n');
        }
        int newline = data.indexOf('\n');
        if (newline < 0) {
            if (data.isEmpty()) {
                out.append("data:\n");
            } else {
                out.append("data: ").append(data).append('\n');
            }
        } else {
            int start = 0;
            while (true) {
                int end = newline < 0 ? data.length() : newline;
                if (end == start) {
                    out.append("data:\n");
                } else {
                    out.append("data: ").append(data, start, end).append('\n');
                }
                if (newline < 0) {
                    break;
                }
                start = newline + 1;
                newline = data.indexOf('\n', start);
            }
        }
        out.append('\n');
        return out.toString();
    }

    public static void encodeTo(SseEvent event, OutputStream out) {
        if (event == null) {
            throw new IllegalArgumentException("event must not be null");
        }
        if (out == null) {
            throw new IllegalArgumentException("out must not be null");
        }
        try {
            if (event.id() != null) {
                out.write(ID_PREFIX);
                out.write(event.id().getBytes(StandardCharsets.UTF_8));
                out.write('\n');
            }
            if (event.retry() != null) {
                out.write(RETRY_PREFIX);
                out.write(Integer.toString(event.retry()).getBytes(StandardCharsets.US_ASCII));
                out.write('\n');
            }
            if (!"message".equals(event.event())) {
                out.write(EVENT_PREFIX);
                out.write(event.event().getBytes(StandardCharsets.UTF_8));
                out.write('\n');
            }
            String data = event.data();
            int newline = data.indexOf('\n');
            if (newline < 0) {
                if (data.isEmpty()) {
                    out.write(EMPTY_DATA_LINE);
                } else {
                    out.write(DATA_PREFIX);
                    out.write(data.getBytes(StandardCharsets.UTF_8));
                    out.write('\n');
                }
            } else {
                int start = 0;
                while (true) {
                    int end = newline < 0 ? data.length() : newline;
                    if (end == start) {
                        out.write(EMPTY_DATA_LINE);
                    } else {
                        out.write(DATA_PREFIX);
                        out.write(data.substring(start, end).getBytes(StandardCharsets.UTF_8));
                        out.write('\n');
                    }
                    if (newline < 0) {
                        break;
                    }
                    start = newline + 1;
                    newline = data.indexOf('\n', start);
                }
            }
            out.write('\n');
        } catch (IOException e) {
            throw ProtocolException.internal("failed to encode SSE event", e);
        }
    }

    public static byte[] encode(SseEvent event) {
        if (event == null) {
            throw new IllegalArgumentException("event must not be null");
        }
        ByteArrayOutputStream out = new ByteArrayOutputStream(event.data().length() + 48);
        encodeTo(event, out);
        return out.toByteArray();
    }
}
