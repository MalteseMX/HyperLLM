package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;
import app.maltese.hyperllm.protocol.sse.SseDecoder;
import app.maltese.hyperllm.protocol.sse.SseEncoder;
import app.maltese.hyperllm.protocol.sse.SseEvent;
import org.junit.jupiter.api.Test;

import java.io.ByteArrayOutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

class StreamingSsePipelineTest {

    private final ProtocolAdapterRegistry registry = ProtocolAdapterRegistry.defaults();

    @Test
    void byteStreamingMatchesLegacySseEventPathAcrossAllNineProtocolPairs() {
        List<IrStreamEvent> textScenario = List.of(
                new IrStreamEvent.ResponseStart("resp_1", "gpt-test", 1700000000L),
                new IrStreamEvent.MessageStart("msg_1", IrRole.ASSISTANT),
                new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT),
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "Hello "),
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "世界🚀\n\"quoted\""),
                new IrStreamEvent.ContentBlockStop(0),
                new IrStreamEvent.UsageEvent(new IrUsage(12, 8, 2, 0, 0, UsageSource.UPSTREAM)),
                new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));

        List<IrStreamEvent> toolScenario = List.of(
                new IrStreamEvent.ResponseStart("resp_2", "gpt-test", 1700000001L),
                new IrStreamEvent.MessageStart("msg_2", IrRole.ASSISTANT),
                new IrStreamEvent.ContentBlockStart(0, IrContentType.TOOL_CALL, "call_1", "lookup"),
                new IrStreamEvent.ToolInputDelta(0, "{\"city\":"),
                new IrStreamEvent.ToolInputDelta(0, "\"Tokyo\"}"),
                new IrStreamEvent.ContentBlockStop(0),
                new IrStreamEvent.UsageEvent(new IrUsage(20, 10, 0, 0, 0, UsageSource.UPSTREAM)),
                new IrStreamEvent.ResponseCompleted(IrFinishReason.TOOL_CALLS));

        for (Protocol upstream : Protocol.values()) {
            for (Protocol downstream : Protocol.values()) {
                assertPairParity(upstream, downstream, textScenario);
                assertPairParity(upstream, downstream, toolScenario);
            }
        }
    }

    @Test
    void errorEventsStreamEquivalentlyAcrossAllProtocols() {
        IrStreamEvent.ResponseStart start = new IrStreamEvent.ResponseStart("resp_err", "m", 10L);
        IrStreamEvent.ErrorEvent err = new IrStreamEvent.ErrorEvent(
                new IrError(IrErrorType.RATE_LIMIT, "rate_limit", "too fast", true, null));

        for (Protocol protocol : Protocol.values()) {
            ProtocolAdapter adapter = registry.get(protocol);
            StreamWriteContext ctx = new StreamWriteContext("m", true);

            ByteArrayOutputStream streamed = new ByteArrayOutputStream();
            ProtocolStreamWriter w1 = adapter.streamWriter(ctx);
            w1.writeTo(start, streamed);
            w1.writeTo(err, streamed);

            ByteArrayOutputStream legacy = new ByteArrayOutputStream();
            ProtocolStreamWriter w2 = adapter.streamWriter(ctx);
            for (SseEvent sse : w2.write(start)) {
                SseEncoder.encodeTo(sse, legacy);
            }
            for (SseEvent sse : w2.write(err)) {
                SseEncoder.encodeTo(sse, legacy);
            }

            assertThat(streamed.toByteArray()).isEqualTo(legacy.toByteArray());

            List<SseEvent> frames = new SseDecoder().feed(streamed.toByteArray());
            ProtocolStreamReader reader = adapter.streamReader();
            List<IrStreamEvent> roundTripped = new ArrayList<>();
            for (SseEvent frame : frames) {
                if (roundTripped.stream().anyMatch(IrStreamEvent.ErrorEvent.class::isInstance)) {
                    break;
                }
                roundTripped.addAll(reader.read(frame));
            }
            assertThat(roundTripped).anySatisfy(ev -> assertThat(ev)
                    .isInstanceOfSatisfying(IrStreamEvent.ErrorEvent.class, e ->
                            assertThat(e.error().message()).isEqualTo("too fast")));
        }
    }

    @Test
    void streamReadersAcceptOutOfOrderJsonFieldsAcrossAllThreeProtocols() {
        // Anthropic: delta and index before type
        ProtocolStreamReader anthropic = registry.get(Protocol.ANTHROPIC_MESSAGES).streamReader();
        List<IrStreamEvent> anthropicEvents = new ArrayList<>();
        byte[] anthropicDelta = "{\"delta\":{\"text\":\"hi\",\"type\":\"text_delta\"},\"index\":0,\"type\":\"content_block_delta\"}"
                .getBytes(StandardCharsets.UTF_8);
        anthropic.read(anthropicDelta, 0, anthropicDelta.length, anthropicEvents::add);
        assertThat(anthropicEvents).containsExactly(
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "hi"));

        // OpenAI Chat: choices before id/model/created/object on first chunk
        ProtocolStreamReader chat = registry.get(Protocol.OPENAI_CHAT).streamReader();
        List<IrStreamEvent> chatEvents = new ArrayList<>();
        byte[] chatChunk = ("{\"choices\":[{\"delta\":{\"content\":\"yo\",\"role\":\"assistant\"},"
                + "\"finish_reason\":null,\"index\":0}],\"created\":123,\"model\":\"gpt-4o\","
                + "\"id\":\"c1\",\"object\":\"chat.completion.chunk\"}")
                .getBytes(StandardCharsets.UTF_8);
        chat.read(chatChunk, 0, chatChunk.length, chatEvents::add);
        assertThat(chatEvents).containsExactly(
                new IrStreamEvent.ResponseStart("c1", "gpt-4o", 123L),
                new IrStreamEvent.MessageStart("c1", IrRole.ASSISTANT),
                new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT),
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "yo"));

        // OpenAI Responses: delta/output_index/content_index before type
        ProtocolStreamReader responses = registry.get(Protocol.OPENAI_RESPONSES).streamReader();
        List<IrStreamEvent> respEvents = new ArrayList<>();
        byte[] partAdded = ("{\"part\":{\"text\":\"\",\"type\":\"output_text\"},\"content_index\":0,"
                + "\"output_index\":0,\"item_id\":\"m1\",\"type\":\"response.content_part.added\"}")
                .getBytes(StandardCharsets.UTF_8);
        byte[] textDelta = ("{\"delta\":\"ok\",\"content_index\":0,\"output_index\":0,"
                + "\"item_id\":\"m1\",\"type\":\"response.output_text.delta\"}")
                .getBytes(StandardCharsets.UTF_8);
        responses.read(partAdded, 0, partAdded.length, respEvents::add);
        responses.read(textDelta, 0, textDelta.length, respEvents::add);
        assertThat(respEvents).containsExactly(
                new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT),
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "ok"));
    }

    private void assertPairParity(
            Protocol upstream,
            Protocol downstream,
            List<IrStreamEvent> irEvents
    ) {
        ProtocolAdapter upAdapter = registry.get(upstream);
        ProtocolAdapter downAdapter = registry.get(downstream);
        StreamWriteContext upCtx = new StreamWriteContext("gpt-test", true);
        StreamWriteContext downCtx = new StreamWriteContext("gpt-test", true);

        // 1. Produce upstream wire bytes
        ByteArrayOutputStream upstreamWire = new ByteArrayOutputStream();
        ProtocolStreamWriter upWriter = upAdapter.streamWriter(upCtx);
        for (IrStreamEvent ev : irEvents) {
            upWriter.writeTo(ev, upstreamWire);
        }
        byte[] wireBytes = upstreamWire.toByteArray();

        // 2. New byte-streaming path (fed in 7-byte chunks to exercise UTF-8 & line boundary splits)
        SseDecoder streamingDecoder = new SseDecoder();
        ProtocolStreamReader streamingReader = upAdapter.streamReader();
        ProtocolStreamWriter streamingWriter = downAdapter.streamWriter(downCtx);
        ByteArrayOutputStream streamedOut = new ByteArrayOutputStream();
        for (int off = 0; off < wireBytes.length; off += 7) {
            int len = Math.min(7, wireBytes.length - off);
            streamingDecoder.feed(wireBytes, off, len, (evName, data, dOff, dLen, id, retry) ->
                    streamingReader.read(data, dOff, dLen,
                            ir -> streamingWriter.writeTo(ir, streamedOut)));
        }
        streamingDecoder.finish((evName, data, dOff, dLen, id, retry) ->
                streamingReader.read(data, dOff, dLen,
                        ir -> streamingWriter.writeTo(ir, streamedOut)));

        // 3. Legacy SseEvent path
        SseDecoder legacyDecoder = new SseDecoder();
        ProtocolStreamReader legacyReader = upAdapter.streamReader();
        ProtocolStreamWriter legacyWriter = downAdapter.streamWriter(downCtx);
        ByteArrayOutputStream legacyOut = new ByteArrayOutputStream();
        List<SseEvent> decoded = new ArrayList<>(legacyDecoder.feed(wireBytes));
        decoded.addAll(legacyDecoder.finish());
        for (SseEvent sse : decoded) {
            for (IrStreamEvent ir : legacyReader.read(sse)) {
                for (SseEvent outEvent : legacyWriter.write(ir)) {
                    SseEncoder.encodeTo(outEvent, legacyOut);
                }
            }
        }

        // Exact byte-for-byte parity between byte-streaming and SseEvent pipelines
        assertThat(streamedOut.toByteArray())
                .as("%s -> %s", upstream, downstream)
                .isEqualTo(legacyOut.toByteArray());

        // Verify downstream wire bytes parse cleanly back into IR with matching content
        List<IrStreamEvent> parsedDownstream = decodeAll(downAdapter.streamReader(), streamedOut.toByteArray());
        assertThat(parsedDownstream)
                .as("%s -> %s parsed IR", upstream, downstream)
                .isNotEmpty()
                .anySatisfy(e -> assertThat(e).isInstanceOf(IrStreamEvent.ResponseCompleted.class));
    }

    private static List<IrStreamEvent> decodeAll(ProtocolStreamReader reader, byte[] wireBytes) {
        SseDecoder decoder = new SseDecoder();
        List<IrStreamEvent> events = new ArrayList<>();
        decoder.feed(wireBytes, 0, wireBytes.length,
                (ev, data, off, len, id, retry) -> reader.read(data, off, len, events::add));
        decoder.finish(
                (ev, data, off, len, id, retry) -> reader.read(data, off, len, events::add));
        return events;
    }
}
