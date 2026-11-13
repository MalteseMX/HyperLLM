package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import tools.jackson.core.JacksonException;
import tools.jackson.core.JsonGenerator;
import tools.jackson.core.JsonParser;
import tools.jackson.core.StreamWriteFeature;
import tools.jackson.core.json.JsonFactory;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.JsonNodeFactory;
import tools.jackson.databind.node.ObjectNode;

import java.io.ByteArrayOutputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.util.Arrays;
import java.util.function.Consumer;

/**
 * Shared Jackson 3 entry points.
 */
public final class JsonSupport {

    private static final JsonMapper MAPPER = JsonMapper.builder().build();
    private static final JsonMapper UNCLOSED_STREAM_MAPPER = JsonMapper.builder(
            JsonFactory.builder()
                    .disable(StreamWriteFeature.AUTO_CLOSE_TARGET)
                    .build())
            .build();

    private JsonSupport() {
    }

    /**
     * A length-bounded view over a UTF-8 JSON byte buffer, avoiding an extra
     * {@code ByteArrayOutputStream.toByteArray()} copy.
     */
    public static final class ByteSlice {
        private final byte[] bytes;
        private final int length;

        ByteSlice(byte[] bytes, int length) {
            this.bytes = bytes;
            this.length = length;
        }

        public byte[] array() {
            return bytes;
        }

        public int length() {
            return length;
        }

        public ByteBuffer asByteBuffer() {
            return ByteBuffer.wrap(bytes, 0, length);
        }

        public byte[] toByteArray() {
            return Arrays.copyOf(bytes, length);
        }
    }

    private static final class ExposedByteArrayOutputStream extends ByteArrayOutputStream {
        ExposedByteArrayOutputStream(int initialCapacity) {
            super(Math.max(initialCapacity, 64));
        }

        ByteSlice toSlice() {
            return new ByteSlice(buf, count);
        }
    }

    public static JsonParser createParser(byte[] json) {
        if (json == null || json.length == 0) {
            throw ProtocolException.invalidRequest("JSON body must not be empty");
        }
        try {
            return MAPPER.createParser(json);
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public static JsonParser createParser(byte[] json, int offset, int length) {
        if (json == null || length <= 0) {
            throw ProtocolException.invalidRequest("JSON body must not be empty");
        }
        try {
            return MAPPER.createParser(json, offset, length);
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public static JsonGenerator createGenerator(OutputStream out) {
        try {
            return MAPPER.createGenerator(out);
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to create JSON generator", e);
        }
    }

    /**
     * Creates a UTF-8 {@link JsonGenerator} that flushes on close without closing {@code out}.
     */
    public static JsonGenerator createUnclosedGenerator(OutputStream out) {
        try {
            return UNCLOSED_STREAM_MAPPER.createGenerator(out);
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to create JSON generator", e);
        }
    }

    public static ByteSlice writeToSlice(int estimatedBytes, Consumer<JsonGenerator> writer) {
        ExposedByteArrayOutputStream out = new ExposedByteArrayOutputStream(estimatedBytes);
        try (JsonGenerator generator = MAPPER.createGenerator(out)) {
            writer.accept(generator);
        } catch (ProtocolException e) {
            throw e;
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to write JSON", e);
        }
        return out.toSlice();
    }

    public static JsonNode writeToNode(Consumer<JsonGenerator> writer) {
        ByteSlice slice = writeToSlice(512, writer);
        try {
            JsonNode node = MAPPER.readTree(slice.array(), 0, slice.length());
            if (node == null) {
                throw ProtocolException.internal("failed to write JSON", null);
            }
            return node;
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to write JSON", e);
        }
    }

    public static JsonNode parse(String json) {
        if (json == null || json.isBlank()) {
            throw ProtocolException.invalidRequest("JSON body must not be empty");
        }
        try {
            JsonNode node = MAPPER.readTree(json);
            if (node == null) {
                throw ProtocolException.invalidRequest("JSON body must not be empty");
            }
            return node;
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public static JsonNode parse(byte[] json) {
        if (json == null || json.length == 0) {
            throw ProtocolException.invalidRequest("JSON body must not be empty");
        }
        try {
            JsonNode node = MAPPER.readTree(json);
            if (node == null) {
                throw ProtocolException.invalidRequest("JSON body must not be empty");
            }
            return node;
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public static String write(JsonNode node) {
        if (node == null) {
            throw ProtocolException.invalidRequest("JSON node must not be null");
        }
        try {
            return MAPPER.writeValueAsString(node);
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to write JSON", e);
        }
    }

    public static byte[] writeBytes(JsonNode node) {
        if (node == null) {
            throw ProtocolException.invalidRequest("JSON node must not be null");
        }
        try {
            return MAPPER.writeValueAsBytes(node);
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to write JSON", e);
        }
    }

    public static ObjectNode objectNode() {
        return JsonNodeFactory.instance.objectNode();
    }

    public static ArrayNode arrayNode() {
        return JsonNodeFactory.instance.arrayNode();
    }

    public static JsonMapper mapper() {
        return MAPPER;
    }
}
