package app.maltese.hyperllm.protocol.sse;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import org.junit.jupiter.api.Test;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class SseDecoderTest {

    @Test
    void parsesEventAndMultilineData() {
        SseDecoder decoder = new SseDecoder();

        List<SseEvent> events = decoder.feed(bytes(
                "event: delta\ndata: hello\ndata: world\n\n"));

        assertThat(events).containsExactly(
                new SseEvent("delta", "hello\nworld", null, null));
    }

    @Test
    void ignoresCommentsAndHandlesCrLf() {
        SseDecoder decoder = new SseDecoder();

        List<SseEvent> events = decoder.feed(bytes(
                ": keepalive\r\n\r\ndata: x\r\n\r\n"));

        assertThat(events).containsExactly(new SseEvent("message", "x", null, null));
    }

    @Test
    void decodesUtf8SplitAcrossEveryByte() {
        SseDecoder decoder = new SseDecoder();
        byte[] frame = bytes("data: 你好\n\n");
        List<SseEvent> events = new ArrayList<>();

        for (byte b : frame) {
            events.addAll(decoder.feed(new byte[]{b}));
        }

        assertThat(events).containsExactly(new SseEvent("message", "你好", null, null));
    }

    @Test
    void dispatchesMultipleEventsInOneChunk() {
        SseDecoder decoder = new SseDecoder();

        List<SseEvent> events = decoder.feed(bytes(
                "data: one\n\ndata: two\n\n"));

        assertThat(events).extracting(SseEvent::data)
                .containsExactly("one", "two");
    }

    @Test
    void finishDispatchesIncompleteFinalFrame() {
        SseDecoder decoder = new SseDecoder();

        assertThat(decoder.feed(bytes("data: tail"))).isEmpty();
        assertThat(decoder.finish())
                .containsExactly(new SseEvent("message", "tail", null, null));
    }

    @Test
    void keepsLastEventIdAndRetry() {
        SseDecoder decoder = new SseDecoder();

        List<SseEvent> events = decoder.feed(bytes(
                "id: 7\nretry: 1500\ndata: first\n\ndata: second\n\n"));

        assertThat(events).containsExactly(
                new SseEvent("message", "first", "7", 1500),
                new SseEvent("message", "second", "7", 1500));
    }

    @Test
    void rejectsMalformedUtf8() {
        SseDecoder decoder = new SseDecoder();

        assertThatThrownBy(() -> {
            decoder.feed(new byte[]{(byte) 0xC3});
            decoder.feed(new byte[]{0x28});
        }).isInstanceOf(ProtocolException.class)
                .hasMessageContaining("UTF-8");
    }

    @Test
    void rejectsRfc3629InvalidUtf8EdgeCases() {
        byte[][] invalidInputs = {
                {(byte) 0xC0, (byte) 0xAF},                         // overlong 2-byte
                {(byte) 0xE0, (byte) 0x80, (byte) 0xAF},            // overlong 3-byte
                {(byte) 0xED, (byte) 0xA0, (byte) 0x80},            // UTF-16 surrogate
                {(byte) 0xF4, (byte) 0x90, (byte) 0x80, (byte) 0x80}, // > U+10FFFF
                {(byte) 0x80}                                       // stray continuation
        };
        for (byte[] bad : invalidInputs) {
            SseDecoder decoder = new SseDecoder();
            assertThatThrownBy(() -> decoder.feed(bad))
                    .isInstanceOf(ProtocolException.class)
                    .hasMessageContaining("UTF-8");
        }

        SseDecoder truncated = new SseDecoder();
        truncated.feed(new byte[]{'d', 'a', 't', 'a', ':', ' ', (byte) 0xE4, (byte) 0xBD});
        assertThatThrownBy(truncated::finish)
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("UTF-8");
    }

    @Test
    void decodesFourByteEmojiAndSplitCrLfViaByteSliceConsumer() {
        SseDecoder decoder = new SseDecoder();
        byte[] payload = bytes("event: content_block_delta\r\ndata: hi🚀\r\n\r\n");
        List<String> events = new ArrayList<>();
        List<String> payloads = new ArrayList<>();

        for (int i = 0; i < payload.length; i++) {
            byte[] padded = new byte[]{0x7F, payload[i], 0x7F};
            decoder.feed(padded, 1, 1, (ev, data, off, len, id, retry) -> {
                events.add(ev);
                payloads.add(new String(data, off, len, StandardCharsets.UTF_8));
            });
        }
        decoder.finish((ev, data, off, len, id, retry) -> {
            events.add(ev);
            payloads.add(new String(data, off, len, StandardCharsets.UTF_8));
        });

        assertThat(events).containsExactly("content_block_delta");
        assertThat(payloads).containsExactly("hi🚀");
    }

    @Test
    void dispatchesEmptyDataLine() {
        SseDecoder decoder = new SseDecoder();

        assertThat(decoder.feed(bytes("data:\n\n")))
                .containsExactly(new SseEvent("message", "", null, null));
    }

    private static byte[] bytes(String value) {
        return value.getBytes(StandardCharsets.UTF_8);
    }
}
