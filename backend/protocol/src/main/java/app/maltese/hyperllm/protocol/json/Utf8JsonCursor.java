package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import tools.jackson.core.JacksonException;
import tools.jackson.core.JsonParser;
import tools.jackson.core.JsonToken;
import tools.jackson.databind.JsonNode;

import java.util.ArrayList;
import java.util.List;

/**
 * Streaming UTF-8 JSON parser cursor over a contiguous {@code byte[]} request body.
 *
 * <p>Supports zero-copy extraction of large JSON strings as {@link JsonText} slices
 * by letting Jackson's {@code _skipString()} validate escapes and UTF-8 in-place
 * without allocating a {@code TextBuffer} or {@link String}.</p>
 */
public final class Utf8JsonCursor implements AutoCloseable {

    private final byte[] source;
    private final int baseOffset;
    private final int endOffset;
    private final JsonParser parser;
    private JsonToken current;
    private boolean bufferedNext;

    public Utf8JsonCursor(byte[] source) {
        this(source, 0, source == null ? 0 : source.length);
    }

    public Utf8JsonCursor(byte[] source, int offset, int length) {
        this.source = source;
        this.baseOffset = offset;
        this.endOffset = offset + length;
        this.parser = JsonSupport.createParser(source, offset, length);
    }

    public JsonToken nextToken() {
        if (bufferedNext) {
            bufferedNext = false;
            return current;
        }
        try {
            current = parser.nextToken();
            return current;
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public JsonToken currentToken() {
        return current;
    }

    public String currentName() {
        return parser.currentName();
    }

    public void requireObject(String context) {
        if (current != JsonToken.START_OBJECT) {
            throw ProtocolException.invalidRequest(context + " must be a JSON object");
        }
    }

    public void requireArray(String context, String field) {
        if (current == JsonToken.VALUE_NULL) {
            throw ProtocolException.invalidRequest(context + " requires field '" + field + "'");
        }
        if (current != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an array");
        }
    }

    public String readString(String context, String field) {
        if (current != JsonToken.VALUE_STRING) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a string");
        }
        return readCurrentString();
    }

    public String readRequiredString(String context, String field) {
        if (current == JsonToken.VALUE_NULL) {
            throw ProtocolException.invalidRequest(context + " requires field '" + field + "'");
        }
        return readString(context, field);
    }

    public String readNullableString(String context, String field) {
        if (current == JsonToken.VALUE_NULL) {
            return null;
        }
        return readString(context, field);
    }

    public String readOptionalString(String context, String field) {
        if (current == JsonToken.VALUE_NULL || current != JsonToken.VALUE_STRING) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a string");
        }
        return readCurrentString();
    }

    public String readCurrentString() {
        try {
            return parser.getString();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public int readInt(String context, String field) {
        if (current != JsonToken.VALUE_NUMBER_INT) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an integer");
        }
        try {
            return parser.getIntValue();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public int readRequiredInt(String context, String field) {
        if (current == JsonToken.VALUE_NULL) {
            throw ProtocolException.invalidRequest(context + " requires field '" + field + "'");
        }
        return readInt(context, field);
    }

    public long readRequiredLong(String context, String field) {
        if (current == JsonToken.VALUE_NULL) {
            throw ProtocolException.invalidRequest(context + " requires field '" + field + "'");
        }
        if (current != JsonToken.VALUE_NUMBER_INT) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an integer");
        }
        try {
            return parser.getLongValue();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public int readOptionalInt(String context, String field) {
        if (current == JsonToken.VALUE_NULL || current != JsonToken.VALUE_NUMBER_INT) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an integer");
        }
        try {
            return parser.getIntValue();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public double readDouble(String context, String field) {
        if (current != JsonToken.VALUE_NUMBER_INT && current != JsonToken.VALUE_NUMBER_FLOAT) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a number");
        }
        try {
            return parser.getDoubleValue();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public boolean readBoolean(String context, String field) {
        if (current != JsonToken.VALUE_TRUE && current != JsonToken.VALUE_FALSE) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a boolean");
        }
        return current == JsonToken.VALUE_TRUE;
    }

    public Boolean readNullableBoolean(String context, String field) {
        if (current == JsonToken.VALUE_NULL) {
            return null;
        }
        return readBoolean(context, field);
    }

    public List<String> readStringList(String context, String field) {
        if (current != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an array of strings");
        }
        List<String> values = new ArrayList<>();
        while (nextToken() != JsonToken.END_ARRAY) {
            if (current != JsonToken.VALUE_STRING) {
                throw ProtocolException.invalidRequest(
                        context + " field '" + field + "' must be an array of strings");
            }
            values.add(readCurrentString());
        }
        return List.copyOf(values);
    }

    public JsonNode readTree() {
        try {
            return parser.readValueAsTree();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public void skipValue() {
        try {
            parser.skipChildren();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    /**
     * Extracts the current {@link JsonToken#VALUE_STRING} token as a zero-copy
     * {@link JsonText} slice without decoding UTF-8 to UTF-16 or allocating a {@link String}.
     */
    public JsonText readRawText() {
        if (current != JsonToken.VALUE_STRING) {
            throw ProtocolException.invalidRequest("expected a JSON string");
        }
        long openOffsetLong = parser.currentTokenLocation().getByteOffset();
        if (openOffsetLong < 0 || baseOffset + openOffsetLong >= endOffset) {
            return JsonText.of(readCurrentString());
        }
        int openQuote = baseOffset + (int) openOffsetLong;
        if (source[openQuote] != '"') {
            return JsonText.of(readCurrentString());
        }

        // Advance parser once: UTF8StreamJsonParser runs _skipString() in-place,
        // performing full RFC 8259 escape and UTF-8 validation with zero TextBuffer allocation.
        JsonToken after;
        try {
            after = parser.nextToken();
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
        current = after;
        bufferedNext = true;

        int limit;
        if (after == null) {
            limit = endOffset;
        } else {
            long afterOffsetLong = parser.currentTokenLocation().getByteOffset();
            int afterAbs = baseOffset + (int) afterOffsetLong;
            if (afterAbs <= openQuote || afterAbs > endOffset) {
                throw ProtocolException.internal("unexpected JSON parser byte offset", null);
            }
            limit = afterAbs;
        }

        int pos = skipTrailingWhitespace(limit - 1, openQuote);
        if (after != null
                && after != JsonToken.END_OBJECT
                && after != JsonToken.END_ARRAY
                && pos > openQuote
                && source[pos] == ',') {
            pos = skipTrailingWhitespace(pos - 1, openQuote);
        }
        if (pos <= openQuote || source[pos] != '"') {
            throw ProtocolException.internal("failed to locate closing quote for JSON string", null);
        }
        return JsonText.rawUtf8(source, openQuote + 1, pos - (openQuote + 1));
    }

    public JsonText readRequiredRawText(String context, String field) {
        if (current == JsonToken.VALUE_NULL) {
            throw ProtocolException.invalidRequest(context + " requires field '" + field + "'");
        }
        if (current != JsonToken.VALUE_STRING) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a string");
        }
        return readRawText();
    }

    private int skipTrailingWhitespace(int pos, int floorExclusive) {
        while (pos > floorExclusive) {
            byte b = source[pos];
            if (b == ' ' || b == '\t' || b == '\n' || b == '\r') {
                pos--;
            } else {
                break;
            }
        }
        return pos;
    }

    @Override
    public void close() {
        parser.close();
    }
}
