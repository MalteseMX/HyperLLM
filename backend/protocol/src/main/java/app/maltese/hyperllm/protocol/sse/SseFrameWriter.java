package app.maltese.hyperllm.protocol.sse;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import tools.jackson.core.JacksonException;
import tools.jackson.core.JsonGenerator;

import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.function.Consumer;

/**
 * Writes UTF-8 SSE frames with JSON payloads directly into an {@link OutputStream},
 * avoiding intermediate {@code JsonNode}, {@code String}, and {@link SseEvent} allocations.
 */
public final class SseFrameWriter {

    public static final byte[] DATA_PREFIX = "data: ".getBytes(StandardCharsets.UTF_8);
    private static final byte[] DONE_FRAME = "data: [DONE]\n\n".getBytes(StandardCharsets.UTF_8);
    private static final byte[] DOUBLE_NEWLINE = "\n\n".getBytes(StandardCharsets.UTF_8);

    private SseFrameWriter() {
    }

    /**
     * Pre-encodes an SSE frame prefix ({@code event: <name>\ndata: } or {@code data: })
     * for reuse across stream events.
     */
    public static byte[] eventDataPrefix(String eventName) {
        if (eventName == null || eventName.isEmpty() || "message".equals(eventName)) {
            return DATA_PREFIX;
        }
        return ("event: " + eventName + "\ndata: ").getBytes(StandardCharsets.UTF_8);
    }

    public static void writeJsonEvent(
            OutputStream out,
            byte[] preencodedPrefix,
            Consumer<JsonGenerator> jsonWriter
    ) {
        try {
            out.write(preencodedPrefix);
            try (JsonGenerator gen = JsonSupport.createUnclosedGenerator(out)) {
                jsonWriter.accept(gen);
            }
            out.write(DOUBLE_NEWLINE);
        } catch (ProtocolException e) {
            throw e;
        } catch (JacksonException | IOException e) {
            throw ProtocolException.internal("failed to write SSE frame", e);
        }
    }

    public static void writeJsonMessage(OutputStream out, Consumer<JsonGenerator> jsonWriter) {
        writeJsonEvent(out, DATA_PREFIX, jsonWriter);
    }

    public static void writeDone(OutputStream out) {
        try {
            out.write(DONE_FRAME);
        } catch (IOException e) {
            throw ProtocolException.internal("failed to write SSE [DONE] frame", e);
        }
    }
}
