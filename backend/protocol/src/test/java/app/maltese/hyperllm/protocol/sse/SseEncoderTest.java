package app.maltese.hyperllm.protocol.sse;

import org.junit.jupiter.api.Test;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicBoolean;

import static org.assertj.core.api.Assertions.assertThat;

class SseEncoderTest {

    @Test
    void formatsEventIdRetryAndMultilineData() {
        SseEvent event = new SseEvent("delta", "line1\nline2", "42", 1000);

        assertThat(SseEncoder.format(event)).isEqualTo(
                "id: 42\nretry: 1000\nevent: delta\ndata: line1\ndata: line2\n\n");
        assertThat(new String(SseEncoder.encode(event), StandardCharsets.UTF_8))
                .isEqualTo(SseEncoder.format(event));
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

    @Test
    void sseFrameWriterStreamsMultipleFramesWithoutClosingTarget() {
        ByteArrayOutputStream delegate = new ByteArrayOutputStream();
        AtomicBoolean closed = new AtomicBoolean();
        OutputStream guarded = new OutputStream() {
            @Override
            public void write(int b) {
                delegate.write(b);
            }

            @Override
            public void write(byte[] b, int off, int len) {
                delegate.write(b, off, len);
            }

            @Override
            public void close() throws IOException {
                closed.set(true);
                super.close();
            }
        };

        byte[] prefix = SseFrameWriter.eventDataPrefix("content_block_delta");
        SseFrameWriter.writeJsonEvent(guarded, prefix, gen -> {
            gen.writeStartObject();
            gen.writeStringProperty("text", "你好");
            gen.writeEndObject();
        });
        SseFrameWriter.writeJsonMessage(guarded, gen -> {
            gen.writeStartObject();
            gen.writeNumberProperty("n", 1);
            gen.writeEndObject();
        });
        SseFrameWriter.writeDone(guarded);

        assertThat(closed).isFalse();
        SseDecoder decoder = new SseDecoder();
        assertThat(decoder.feed(delegate.toByteArray())).containsExactly(
                new SseEvent("content_block_delta", "{\"text\":\"你好\"}", null, null),
                new SseEvent("message", "{\"n\":1}", null, null),
                new SseEvent("message", "[DONE]", null, null));
    }
}
