package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import tools.jackson.core.JacksonException;
import tools.jackson.core.JsonGenerator;
import tools.jackson.core.JsonParser;
import tools.jackson.core.JsonToken;

import java.util.List;

/**
 * Immutable JSON string value that can hold either a materialized Java {@link String}
 * or a validated UTF-8 byte slice of the raw escaped inner content of a JSON string literal
 * (excluding the surrounding {@code "} quotes).
 *
 * <p>When written to a UTF-8 {@link JsonGenerator}, raw slices bypass UTF-16 decoding
 * and JSON re-escaping via {@link JsonGenerator#writeRawUTF8String(byte[], int, int)}.</p>
 */
public final class JsonText {

    private static final JsonText EMPTY = new JsonText("", null, 0, 0);

    private final byte[] rawSource;
    private final int rawOffset;
    private final int rawLength;
    private String materialized;

    private JsonText(String materialized, byte[] rawSource, int rawOffset, int rawLength) {
        this.materialized = materialized;
        this.rawSource = rawSource;
        this.rawOffset = rawOffset;
        this.rawLength = rawLength;
    }

    public static JsonText of(String text) {
        if (text == null) {
            throw new IllegalArgumentException("text must not be null");
        }
        if (text.isEmpty()) {
            return EMPTY;
        }
        return new JsonText(text, null, 0, 0);
    }

    /**
     * Wraps a validated raw UTF-8 JSON string slice.
     *
     * <p>The caller must guarantee that {@code source[innerOffset - 1] == '"'},
     * {@code source[innerOffset + innerLength] == '"'}, and that the inner bytes
     * have already been validated as a legal RFC 8259 UTF-8 JSON string body.</p>
     */
    public static JsonText rawUtf8(byte[] source, int innerOffset, int innerLength) {
        if (source == null) {
            throw new IllegalArgumentException("source must not be null");
        }
        if (innerOffset < 1
                || innerLength < 0
                || innerOffset + innerLength >= source.length
                || source[innerOffset - 1] != '"'
                || source[innerOffset + innerLength] != '"') {
            throw new IllegalArgumentException("invalid raw JSON string slice bounds");
        }
        if (innerLength == 0) {
            return EMPTY;
        }
        return new JsonText(null, source, innerOffset, innerLength);
    }

    public boolean isRawUtf8() {
        return rawSource != null;
    }

    public boolean isMaterialized() {
        return materialized != null;
    }

    public int rawLength() {
        return rawLength;
    }

    public String asString() {
        String value = materialized;
        if (value != null) {
            return value;
        }
        String decoded = decodeRaw(rawSource, rawOffset, rawLength);
        materialized = decoded;
        return decoded;
    }

    public void writeTo(JsonGenerator generator) {
        if (rawSource != null) {
            generator.writeRawUTF8String(rawSource, rawOffset, rawLength);
        } else {
            generator.writeString(materialized);
        }
    }

    public void writePropertyTo(String propertyName, JsonGenerator generator) {
        generator.writeName(propertyName);
        writeTo(generator);
    }

    /**
     * Writes the concatenation of one or more {@link JsonText} segments as a single JSON
     * string value. If all segments are raw UTF-8 slices, copies raw escaped bytes directly
     * without UTF-16 decoding or JSON re-escaping.
     */
    public static void writeConcatenated(List<JsonText> segments, JsonGenerator generator) {
        int size = segments.size();
        if (size == 0) {
            generator.writeString("");
            return;
        }
        if (size == 1) {
            segments.get(0).writeTo(generator);
            return;
        }
        boolean allRaw = true;
        int totalRawLength = 0;
        for (int i = 0; i < size; i++) {
            JsonText segment = segments.get(i);
            if (segment == EMPTY) {
                continue;
            }
            if (!segment.isRawUtf8()) {
                allRaw = false;
                break;
            }
            totalRawLength += segment.rawLength;
        }
        if (allRaw) {
            if (totalRawLength == 0) {
                generator.writeString("");
                return;
            }
            byte[] merged = new byte[totalRawLength];
            int cursor = 0;
            for (int i = 0; i < size; i++) {
                JsonText segment = segments.get(i);
                if (segment.rawLength > 0) {
                    System.arraycopy(segment.rawSource, segment.rawOffset, merged, cursor, segment.rawLength);
                    cursor += segment.rawLength;
                }
            }
            generator.writeRawUTF8String(merged, 0, totalRawLength);
            return;
        }
        int totalChars = 0;
        for (int i = 0; i < size; i++) {
            totalChars += segments.get(i).asString().length();
        }
        StringBuilder sb = new StringBuilder(totalChars);
        for (int i = 0; i < size; i++) {
            sb.append(segments.get(i).asString());
        }
        generator.writeString(sb.toString());
    }

    private static String decodeRaw(byte[] source, int innerOffset, int innerLength) {
        try (JsonParser parser = JsonSupport.createParser(source, innerOffset - 1, innerLength + 2)) {
            JsonToken token = parser.nextToken();
            if (token != JsonToken.VALUE_STRING) {
                throw ProtocolException.internal("failed to decode raw JSON string slice", null);
            }
            return parser.getString();
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to decode raw JSON string slice", e);
        }
    }

    @Override
    public boolean equals(Object other) {
        if (this == other) {
            return true;
        }
        return other instanceof JsonText that && asString().equals(that.asString());
    }

    @Override
    public int hashCode() {
        return asString().hashCode();
    }

    @Override
    public String toString() {
        return asString();
    }
}
