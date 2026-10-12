package app.maltese.hyperllm.protocol.sse;

import org.junit.jupiter.api.Test;

import java.nio.charset.StandardCharsets;

import static org.assertj.core.api.Assertions.assertThat;

class SseEncoderTest {

    @Test
    void formatsEventIdRetryAndMultilineData() {
        SseEvent event = new SseEvent("delta", "line1\nline2", "42", 1000);

        assertThat(SseEncoder.format(event)).isEqualTo(
                "id: 42\nretry: 1000\nevent: delta\ndata: line1\ndata: line2\n\n");
    }

    @Test
    void roundTripsThroughDecoder() {
        SseEvent event = new SseEvent("message", "[DONE]", null, null);

        SseDecoder decoder = new SseDecoder();

        assertThat(decoder.feed(SseEncoder.encode(event)))
                .containsExactly(new SseEvent("message", "[DONE]", null, null));
    }

    @Test
    void encodesUtf8() {
        assertThat(new String(SseEncoder.encode(
                new SseEvent("message", "你好", null, null)), StandardCharsets.UTF_8))
                .contains("data: 你好");
    }
}
