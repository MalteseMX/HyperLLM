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

    private static byte[] bytes(String value) {
        return value.getBytes(StandardCharsets.UTF_8);
    }
}
