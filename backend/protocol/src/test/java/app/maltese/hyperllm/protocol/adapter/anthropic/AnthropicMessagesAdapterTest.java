package app.maltese.hyperllm.protocol.adapter.anthropic;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrThinkingReplay;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.ir.IrTool;
import app.maltese.hyperllm.protocol.ir.IrToolChoice;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import app.maltese.hyperllm.protocol.sse.SseEvent;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class AnthropicMessagesAdapterTest {

    private final AnthropicMessagesAdapter adapter = new AnthropicMessagesAdapter();

    @Test
    void readsRequestWithSystemToolsAndUsageIntent() {
        JsonNode wire = JsonSupport.parse("""
                {
                  "model":"claude-test",
                  "max_tokens":100,
                  "system":[{"type":"text","text":"be concise"}],
                  "messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}],
                  "tools":[{"name":"lookup","description":"look up",
                            "input_schema":{"type":"object"}}],
                  "tool_choice":{"type":"auto"},
                  "stream":true,
                  "temperature":0.2,
                  "top_p":0.9,
                  "stop_sequences":["END"]
                }
                """);

        IrRequest request = adapter.readRequest(wire);

        assertThat(request.model()).isEqualTo("claude-test");
        assertThat(request.maxTokens()).isEqualTo(100);
        assertThat(request.stream()).isTrue();
        assertThat(request.includeUsage()).isTrue();
        assertThat(request.messages()).hasSize(2);
        assertThat(request.messages().get(0).role()).isEqualTo(IrRole.SYSTEM);
        assertThat(request.messages().get(1).role()).isEqualTo(IrRole.USER);
        assertThat(request.tools()).hasSize(1);
        assertThat(request.toolChoice()).isInstanceOf(IrToolChoice.Auto.class);
        assertThat(request.stop()).containsExactly("END");
    }

    @Test
    void defaultsMissingMaxTokens() {
        IrRequest request = adapter.readRequest(JsonSupport.parse("""
                {"model":"claude-test","messages":[{"role":"user","content":"hi"}]}
                """));

        assertThat(request.maxTokens()).isEqualTo(AnthropicMessagesAdapter.DEFAULT_MAX_TOKENS);
    }

    @Test
    void writesRequestWithSystemMessagesAndToolChoice() {
        IrRequest request = new IrRequest(
                "claude-test",
                List.of(
                        IrMessage.text(IrRole.SYSTEM, "be concise"),
                        IrMessage.text(IrRole.USER, "hi")),
                true,
                true,
                256,
                0.1,
                null,
                List.of("END"),
                List.of(new IrTool("lookup", "look up", JsonSupport.parse("{\"type\":\"object\"}"), null)),
                IrToolChoice.named("lookup"),
                false);

        JsonNode wire = adapter.writeRequest(request);

        assertThat(wire.get("model").asString()).isEqualTo("claude-test");
        assertThat(wire.get("max_tokens").asInt()).isEqualTo(256);
        assertThat(wire.get("stream").asBoolean()).isTrue();
        assertThat(wire.get("system").get(0).get("text").asString()).isEqualTo("be concise");
        assertThat(wire.get("messages")).hasSize(1);
        assertThat(wire.get("tools")).hasSize(1);
        assertThat(wire.get("tool_choice").get("type").asString()).isEqualTo("tool");
        assertThat(wire.get("tool_choice").get("name").asString()).isEqualTo("lookup");
        assertThat(wire.get("tool_choice").get("disable_parallel_tool_use").asBoolean()).isTrue();
    }

    @Test
    void preservesToolResultsBeforeUserText() {
        JsonNode wire = JsonSupport.parse("""
                {"model":"claude-test","max_tokens":100,"messages":[
                  {"role":"assistant","content":[
                    {"type":"tool_use","id":"call_1","name":"lookup","input":{}}]},
                  {"role":"user","content":[
                    {"type":"tool_result","tool_use_id":"call_1","content":"ok"},
                    {"type":"text","text":"continue"}]}]}
                """);

        IrRequest request = adapter.readRequest(wire);

        assertThat(request.messages()).extracting(IrMessage::role)
                .containsExactly(IrRole.ASSISTANT, IrRole.USER);
        assertThat(request.messages().get(1).content()).extracting(IrContentBlock::type)
                .containsExactly(IrContentType.TOOL_RESULT, IrContentType.TEXT);
        JsonNode messages = adapter.writeRequest(request).get("messages");
        assertThat(messages).hasSize(2);
        assertThat(messages.get(1).get("role").asString()).isEqualTo("user");
        assertThat(messages.get(1).get("content")).hasSize(2);
        assertThat(messages.get(1).get("content").get(0).get("tool_use_id").asString())
                .isEqualTo("call_1");
        assertThat(messages.get(1).get("content").get(1).get("text").asString())
                .isEqualTo("continue");
    }

    @Test
    void groupsParallelResultsAndKeepsToolTurnsSeparate() {
        IrRequest request = new IrRequest("claude-test", List.of(
                new IrMessage(IrRole.ASSISTANT, List.of(
                        new IrContentBlock.ToolCallBlock("call_1", "lookup", JsonSupport.parse("{}")),
                        new IrContentBlock.ToolCallBlock("call_2", "lookup", JsonSupport.parse("{}")))),
                toolResult("call_2", "second"),
                toolResult("call_1", "first"),
                IrMessage.text(IrRole.USER, "continue"),
                new IrMessage(IrRole.ASSISTANT, List.of(
                        new IrContentBlock.ToolCallBlock("call_3", "lookup", JsonSupport.parse("{}")))),
                toolResult("call_3", "third")),
                false, true, 100, null, null, List.of());

        JsonNode messages = adapter.writeRequest(request).get("messages");

        assertThat(messages).hasSize(4);
        JsonNode results = messages.get(1).get("content");
        assertThat(results).hasSize(3);
        assertThat(results.get(0).get("tool_use_id").asString()).isEqualTo("call_2");
        assertThat(results.get(1).get("tool_use_id").asString()).isEqualTo("call_1");
        assertThat(results.get(2).get("text").asString()).isEqualTo("continue");
        assertThat(messages.get(2).get("role").asString()).isEqualTo("assistant");
        assertThat(messages.get(3).get("content")).hasSize(1);
        assertThat(messages.get(3).get("content").get(0).get("tool_use_id").asString())
                .isEqualTo("call_3");
    }

    @Test
    void rejectsToolResultsAfterUserText() {
        assertThatThrownBy(() -> adapter.readRequest(JsonSupport.parse("""
                {"model":"claude-test","messages":[{"role":"user","content":[
                  {"type":"text","text":"continue"},
                  {"type":"tool_result","tool_use_id":"call_1","content":"ok"}]}]}
                """)))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("tool_result blocks must precede");
    }

    private static IrMessage toolResult(String id, String text) {
        return new IrMessage(IrRole.TOOL, List.of(new IrContentBlock.ToolResultBlock(
                id, List.of(new IrContentBlock.TextBlock(text)), false)));
    }

    @Test
    void readsResponseWithTextToolUseAndThinking() {
        JsonNode wire = JsonSupport.parse("""
                {
                  "id":"msg_1",
                  "type":"message",
                  "role":"assistant",
                  "model":"claude-test",
                  "content":[
                    {"type":"text","text":"hello"},
                    {"type":"tool_use","id":"toolu_1","name":"lookup","input":{"q":"x"}},
                    {"type":"thinking","thinking":"hmm","signature":"sig"}
                  ],
                  "stop_reason":"tool_use",
                  "stop_sequence":null,
                  "usage":{"input_tokens":10,"output_tokens":5,
                           "cache_creation_input_tokens":2,
                           "cache_read_input_tokens":3}
                }
                """);

        IrResponse response = adapter.readResponse(wire);

        assertThat(response.id()).isEqualTo("msg_1");
        assertThat(response.model()).isEqualTo("claude-test");
        assertThat(response.finishReason()).isEqualTo(IrFinishReason.TOOL_CALLS);
        assertThat(response.content()).extracting(IrContentBlock::type)
                .containsExactly(IrContentType.TEXT, IrContentType.TOOL_CALL,
                        IrContentType.THINKING);
        assertThat(response.usage()).isEqualTo(new IrUsage(
                10, 5, 3, 2, 0, UsageSource.UPSTREAM));
    }

    @Test
    void writesResponse() {
        IrResponse response = new IrResponse(
                "msg_1", "claude-test", 0,
                List.of(new IrContentBlock.TextBlock("hello")),
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM),
                IrFinishReason.STOP);

        JsonNode wire = adapter.writeResponse(response);

        assertThat(wire.get("type").asString()).isEqualTo("message");
        assertThat(wire.get("role").asString()).isEqualTo("assistant");
        assertThat(wire.get("stop_reason").asString()).isEqualTo("end_turn");
        assertThat(wire.get("content").get(0).get("text").asString()).isEqualTo("hello");
        assertThat(wire.get("usage").get("input_tokens").asInt()).isEqualTo(10);
    }

    @Test
    void preservesNativeThinkingAndRejectsForeignReplay() {
        JsonNode wire = JsonSupport.parse("""
                {"model":"claude-test","max_tokens":100,"messages":[
                  {"role":"assistant","content":[
                    {"type":"thinking","thinking":"thought","signature":"sig"}]}]}
                """);
        assertThat(adapter.writeRequest(adapter.readRequest(wire)).get("messages"))
                .isEqualTo(wire.get("messages"));
        var block = IrContentBlock.ThinkingBlock.responses(new IrThinkingReplay.OpenAiResponses(
                "rs_1", List.of(), null, "encrypted", "completed"));
        var request = new IrRequest("claude-test",
                List.of(new IrMessage(IrRole.ASSISTANT, List.of(block))),
                false, true, 100, null, null, List.of());
        assertThatThrownBy(() -> adapter.writeRequest(request))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("cannot replay OpenAI Responses reasoning");
    }

    @Test
    void readsError() {
        var error = adapter.readError(JsonSupport.parse("""
                {"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}
                """));

        assertThat(error.type()).isEqualTo(IrErrorType.RATE_LIMIT);
        assertThat(error.retryable()).isTrue();
        assertThat(error.message()).isEqualTo("slow down");
    }

    @Test
    void readsStreamIntoIrEvents() {
        var reader = adapter.streamReader();
        List<IrStreamEvent> events = new ArrayList<>();

        events.addAll(reader.read(SseEvent.event("message_start", """
                {"type":"message_start","message":{
                  "id":"msg_1","type":"message","role":"assistant","model":"claude-test",
                  "content":[],"stop_reason":null,"stop_sequence":null,
                  "usage":{"input_tokens":10,"output_tokens":0}
                }}
                """)));
        events.addAll(reader.read(SseEvent.event("content_block_start", """
                {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}
                """)));
        events.addAll(reader.read(SseEvent.event("content_block_delta", """
                {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}
                """)));
        events.addAll(reader.read(SseEvent.event("content_block_stop", """
                {"type":"content_block_stop","index":0}
                """)));
        events.addAll(reader.read(SseEvent.event("message_delta", """
                {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},
                 "usage":{"output_tokens":5}}
                """)));
        events.addAll(reader.read(SseEvent.event("message_stop", """
                {"type":"message_stop"}
                """)));

        assertThat(events).hasSize(7);
        assertThat(events.get(0)).isInstanceOf(IrStreamEvent.ResponseStart.class);
        assertThat(events.get(1)).isInstanceOf(IrStreamEvent.MessageStart.class);
        assertThat(events.get(2)).isEqualTo(
                new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT));
        assertThat(events.get(3)).isEqualTo(
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "hi"));
        assertThat(events.get(4)).isEqualTo(new IrStreamEvent.ContentBlockStop(0));
        assertThat(events.get(5)).isInstanceOf(IrStreamEvent.UsageEvent.class);
        assertThat(events.get(6)).isEqualTo(
                new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));
    }

    @Test
    void writesStreamEventsAsAnthropicSse() {
        IrRequest request = new IrRequest(
                "claude-test", List.of(IrMessage.text(IrRole.USER, "hi")),
                true, true, 100, null, null, List.of());
        var writer = adapter.streamWriter(request);

        assertThat(writer.write(new IrStreamEvent.ResponseStart("msg_1", "claude-test", 0)))
                .extracting(SseEvent::event).containsExactly("message_start");
        assertThat(writer.write(new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT)))
                .extracting(SseEvent::event).containsExactly("content_block_start");
        assertThat(writer.write(new IrStreamEvent.ContentBlockDelta(
                0, IrContentType.TEXT, "hi")))
                .extracting(SseEvent::event).containsExactly("content_block_delta");
        assertThat(writer.write(new IrStreamEvent.UsageEvent(
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM)))).isEmpty();
        assertThat(writer.write(new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP)))
                .extracting(SseEvent::event)
                .containsExactly("message_delta", "message_stop");
    }

    @Test
    void rejectsUnknownRequestFields() {
        assertThatThrownBy(() -> adapter.readRequest(JsonSupport.parse("""
                {"model":"claude-test","messages":[],"extra":true}
                """)))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("unknown field 'extra'");
    }

    @Test
    void rejectsRefusalContentWhenWriting() {
        IrResponse response = new IrResponse(
                "msg_1", "claude-test", 0,
                List.of(new IrContentBlock.RefusalBlock("no")),
                IrUsage.empty(UsageSource.UPSTREAM),
                IrFinishReason.REFUSAL);

        assertThatThrownBy(() -> adapter.writeResponse(response))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("refusal");
    }
}
