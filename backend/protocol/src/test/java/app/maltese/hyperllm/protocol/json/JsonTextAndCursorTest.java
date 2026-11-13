package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import org.junit.jupiter.api.Test;
import tools.jackson.core.JsonToken;
import tools.jackson.databind.JsonNode;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class JsonTextAndCursorTest {

    @Test
    void cursorExtractsRawSlicesAcrossAllFollowingTokenTypesAndUnicode() {
        String json = """
                {
                  "empty": "",
                  "comma_end": "hello,",
                  "unicode": "中文🚀\\n\\t\\"quote\\"\\\\slash\\u4e2d\\uD83D\\uDE00",
                  "arr": [
                    "before_str",
                    "before_obj",
                    {"k": "inside_obj"},
                    "before_arr",
                    [1],
                    "before_int",
                    42,
                    "before_bool",
                    true,
                    "before_false",
                    false,
                    "before_null",
                    null,
                    "before_end_arr"
                  ],
                  "last": "before_end_obj"
                }
                """;
        byte[] bytes = json.getBytes(StandardCharsets.UTF_8);
        JsonNode expected = JsonSupport.parse(bytes);

        List<JsonText> extracted = new ArrayList<>();
        try (Utf8JsonCursor cursor = new Utf8JsonCursor(bytes)) {
            assertThat(cursor.nextToken()).isEqualTo(JsonToken.START_OBJECT);
            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String name = cursor.currentName();
                JsonToken valueToken = cursor.nextToken();
                if ("arr".equals(name)) {
                    assertThat(valueToken).isEqualTo(JsonToken.START_ARRAY);
                    int idx = 0;
                    while (cursor.nextToken() != JsonToken.END_ARRAY) {
                        if (cursor.currentToken() == JsonToken.VALUE_STRING) {
                            JsonText raw = cursor.readRawText();
                            extracted.add(raw);
                            assertThat(raw.isMaterialized()).isFalse();
                            assertThat(raw.asString()).isEqualTo(expected.get("arr").get(idx).asString());
                        } else {
                            cursor.skipValue();
                        }
                        idx++;
                    }
                } else {
                    JsonText raw = cursor.readRawText();
                    extracted.add(raw);
                    if (!"empty".equals(name)) {
                        assertThat(raw.isRawUtf8()).isTrue();
                        assertThat(raw.isMaterialized()).isFalse();
                    }
                    assertThat(raw.asString()).isEqualTo(expected.get(name).asString());
                }
            }
        }
        assertThat(extracted).hasSize(12);
    }

    @Test
    void rawSliceWrites400KbWithoutMaterializingString() {
        String body = "A中文🚀\"\\n".repeat(45_000);
        String json = "{\"content\":" + JsonSupport.write(JsonSupport.mapper().valueToTree(body)) + "}";
        byte[] bytes = json.getBytes(StandardCharsets.UTF_8);

        JsonText captured = null;
        try (Utf8JsonCursor cursor = new Utf8JsonCursor(bytes)) {
            assertThat(cursor.nextToken()).isEqualTo(JsonToken.START_OBJECT);
            assertThat(cursor.nextToken()).isEqualTo(JsonToken.PROPERTY_NAME);
            assertThat(cursor.currentName()).isEqualTo("content");
            assertThat(cursor.nextToken()).isEqualTo(JsonToken.VALUE_STRING);
            captured = cursor.readRawText();
            assertThat(cursor.nextToken()).isEqualTo(JsonToken.END_OBJECT);
        }

        assertThat(captured).isNotNull();
        assertThat(captured.isRawUtf8()).isTrue();
        assertThat(captured.isMaterialized()).isFalse();

        final JsonText finalCaptured = captured;
        JsonSupport.ByteSlice out = JsonSupport.writeToSlice(bytes.length + 64, gen -> {
            gen.writeStartObject();
            finalCaptured.writePropertyTo("content", gen);
            gen.writeEndObject();
        });

        // Must STILL not have materialized a Java String!
        assertThat(captured.isMaterialized()).isFalse();
        assertThat(JsonSupport.parse(out.toByteArray()).get("content").asString()).isEqualTo(body);
    }

    @Test
    void writeConcatenatedKeepsRawSlicesUnmaterialized() {
        byte[] bytes = "{\"a\":\"hello\\n\",\"b\":\"世界🚀\"}".getBytes(StandardCharsets.UTF_8);
        JsonText a = null;
        JsonText b = null;
        try (Utf8JsonCursor cursor = new Utf8JsonCursor(bytes)) {
            cursor.nextToken();
            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String name = cursor.currentName();
                cursor.nextToken();
                if ("a".equals(name)) {
                    a = cursor.readRawText();
                } else if ("b".equals(name)) {
                    b = cursor.readRawText();
                }
            }
        }

        final JsonText first = a;
        final JsonText second = b;
        JsonSupport.ByteSlice rawConcat = JsonSupport.writeToSlice(128, gen -> {
            gen.writeStartObject();
            gen.writeName("out");
            JsonText.writeConcatenated(List.of(first, JsonText.of(""), second), gen);
            gen.writeEndObject();
        });
        assertThat(first.isMaterialized()).isFalse();
        assertThat(second.isMaterialized()).isFalse();
        assertThat(JsonSupport.parse(rawConcat.toByteArray()).get("out").asString())
                .isEqualTo("hello\n世界🚀");

        // Mixed raw + materialized falls back cleanly
        JsonSupport.ByteSlice mixedConcat = JsonSupport.writeToSlice(128, gen -> {
            gen.writeStartObject();
            gen.writeName("out");
            JsonText.writeConcatenated(List.of(first, JsonText.of(" + extra")), gen);
            gen.writeEndObject();
        });
        assertThat(JsonSupport.parse(mixedConcat.toByteArray()).get("out").asString())
                .isEqualTo("hello\n + extra");
    }

    @Test
    void cursorRejectsMalformedStringsEscapesControlCharsAndInvalidUtf8() {
        List<byte[]> malformed = List.of(
                "{\"t\":\"unclosed}".getBytes(StandardCharsets.UTF_8),
                "{\"t\":\"bad\\xescape\"}".getBytes(StandardCharsets.UTF_8),
                "{\"t\":\"bad\\u123g\"}".getBytes(StandardCharsets.UTF_8),
                "{\"t\":\"raw\nnewline\"}".getBytes(StandardCharsets.UTF_8),
                new byte[]{'{', '"', 't', '"', ':', '"', (byte) 0xFF, (byte) 0xFE, '"', '}'}
        );
        for (byte[] sample : malformed) {
            assertThatThrownBy(() -> {
                try (Utf8JsonCursor cursor = new Utf8JsonCursor(sample)) {
                    cursor.nextToken();
                    cursor.nextToken();
                    cursor.nextToken();
                    cursor.readRawText();
                }
            }).isInstanceOf(ProtocolException.class);
        }
    }

    @Test
    void cursorHandlesTopLevelStringAtEof() {
        byte[] bytes = "\"only-root-string\"   ".getBytes(StandardCharsets.UTF_8);
        try (Utf8JsonCursor cursor = new Utf8JsonCursor(bytes)) {
            assertThat(cursor.nextToken()).isEqualTo(JsonToken.VALUE_STRING);
            JsonText text = cursor.readRawText();
            assertThat(text.isRawUtf8()).isTrue();
            assertThat(text.isMaterialized()).isFalse();
            assertThat(text.asString()).isEqualTo("only-root-string");
            assertThat(cursor.nextToken()).isNull();
        }
    }
}
