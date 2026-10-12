package app.maltese.hyperllm.protocol.adapter.openai;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrState;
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

class OpenAiResponsesAdapterTest {

    private final OpenAiResponsesAdapter adapter = new OpenAiResponsesAdapter();

    @Test
    void readsRequestWithStateToolsAndFunctionItems() {
        JsonNode wire = JsonSupport.parse("""
                {
                  "model":"gpt-5",
                  "instructions":"be concise",
                  "input":[
                    {"role":"user","content":[{"type":"input_text","text":"hi"}]},
                    {"type":"function_call","call_id":"call_1","name":"lookup",
                     "arguments":"{\\"q\\":\\"x\\"}"},
                    {"type":"function_call_output","call_id":"call_1","output":"ok"}
                  ],
                  "tools":[{"type":"function","name":"lookup",
                            "parameters":{"type":"object"}}],
                  "tool_choice":{"type":"function","name":"lookup"},
                  "max_output_tokens":100,
                  "stream":true,
                  "store":false,
                  "previous_response_id":"resp_0",
                  "background":true,
                  "parallel_tool_calls":false
                }
                """);

        IrRequest request = adapter.readRequest(wire);

        assertThat(request.model()).isEqualTo("gpt-5");
        assertThat(request.maxTokens()).isEqualTo(100);
        assertThat(request.stream()).isTrue();
        assertThat(request.includeUsage()).isTrue();
        assertThat(request.messages()).extracting(IrMessage::role)
                .containsExactly(IrRole.SYSTEM, IrRole.USER, IrRole.ASSISTANT, IrRole.TOOL);
        assertThat(request.messages().get(2).content().get(0).type())
                .isEqualTo(IrContentType.TOOL_CALL);
        assertThat(request.messages().get(3).content().get(0))
                .isInstanceOf(IrContentBlock.ToolResultBlock.class);
        assertThat(request.tools()).hasSize(1);
        assertThat(request.toolChoice()).isInstanceOf(IrToolChoice.Named.class);
        assertThat(request.parallelToolCalls()).isFalse();
        assertThat(request.state())
                .isEqualTo(new IrState("resp_0", false, true));
    }

    @Test
    void writesRequestWithInstructionsAndState() {
        IrRequest request = new IrRequest(
                "gpt-5",
                List.of(
                        IrMessage.text(IrRole.SYSTEM, "be concise"),
                        IrMessage.text(IrRole.USER, "hi"),
                        new IrMessage(IrRole.ASSISTANT, List.of(
                                new IrContentBlock.ToolCallBlock(
                                        "call_1", "lookup", JsonSupport.parse("{\"q\":\"x\"}")))),
                        new IrMessage(IrRole.TOOL, List.of(
                                new IrContentBlock.ToolResultBlock(
                                        "call_1",
                                        List.of(new IrContentBlock.TextBlock("ok")),
                                        false)))),
                true,
                true,
                100,
                0.1,
                null,
                List.of(),
                List.of(new IrTool(
                        "lookup", "look up", JsonSupport.parse("{\"type\":\"object\"}"), null)),
                IrToolChoice.named("lookup"),
                false,
                new IrState("resp_0", false, true));

        JsonNode wire = adapter.writeRequest(request);

        assertThat(wire.get("instructions").asString()).isEqualTo("be concise");
        assertThat(wire.get("max_output_tokens").asInt()).isEqualTo(100);
        assertThat(wire.get("stream").asBoolean()).isTrue();
        assertThat(wire.get("store").asBoolean()).isFalse();
        assertThat(wire.get("previous_response_id").asString()).isEqualTo("resp_0");
        assertThat(wire.get("background").asBoolean()).isTrue();
        assertThat(wire.get("input")).hasSize(3);
        assertThat(wire.get("input").get(1).get("type").asString()).isEqualTo("function_call");
        assertThat(wire.get("input").get(2).get("type").asString())
                .isEqualTo("function_call_output");
        assertThat(wire.get("tool_choice").get("name").asString()).isEqualTo("lookup");
    }

    @Test
    void readsResponseWithMessageFunctionCallAndReasoning() {
        JsonNode wire = JsonSupport.parse("""
                {
                  "id":"resp_1","object":"response","created_at":1,"model":"gpt-5",
                  "status":"completed",
                  "output":[
                    {"type":"message","id":"msg_1","status":"completed","role":"assistant",
                     "content":[{"type":"output_text","text":"hello","annotations":[]}]},
                    {"type":"function_call","id":"fc_1","call_id":"call_1",
                     "name":"lookup","arguments":"{\\"q\\":\\"x\\"}","status":"completed"},
                    {"type":"reasoning","id":"rs_1","status":"completed",
                     "summary":[{"type":"summary_text","text":"thought"}]}
                  ],
                  "usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15,
                    "input_tokens_details":{"cached_tokens":2},
                    "output_tokens_details":{"reasoning_tokens":1}}
                }
                """);

        IrResponse response = adapter.readResponse(wire);

        assertThat(response.finishReason()).isEqualTo(IrFinishReason.TOOL_CALLS);
        assertThat(response.content()).extracting(IrContentBlock::type)
                .containsExactly(IrContentType.TEXT, IrContentType.TOOL_CALL,
                        IrContentType.THINKING);
        assertThat(response.usage()).isEqualTo(new IrUsage(
                10, 5, 2, 0, 1, UsageSource.UPSTREAM));
    }

    @Test
    void writesResponseWithMessageFunctionCallAndReasoning() {
        IrResponse response = new IrResponse(
                "resp_1", "gpt-5", 1,
                List.of(
                        new IrContentBlock.TextBlock("hello"),
                        new IrContentBlock.ToolCallBlock(
                                "call_1", "lookup", JsonSupport.parse("{\"q\":\"x\"}")),
                        new IrContentBlock.ThinkingBlock("thought", null)),
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM),
                IrFinishReason.TOOL_CALLS);

        JsonNode wire = adapter.writeResponse(response);

        assertThat(wire.get("object").asString()).isEqualTo("response");
        assertThat(wire.get("status").asString()).isEqualTo("completed");
        assertThat(wire.get("output")).hasSize(3);
        assertThat(wire.get("output").get(0).get("type").asString()).isEqualTo("message");
        assertThat(wire.get("output").get(1).get("type").asString()).isEqualTo("function_call");
        assertThat(wire.get("output").get(2).get("type").asString()).isEqualTo("reasoning");
        assertThat(wire.get("usage").get("input_tokens").asInt()).isEqualTo(10);
    }

    @Test
    void readsError() {
        var error = adapter.readError(JsonSupport.parse("""
                {"error":{"message":"bad request","type":"invalid_request_error","code":null}}
                """));

        assertThat(error.type()).isEqualTo(IrErrorType.INVALID_REQUEST);
        assertThat(error.message()).isEqualTo("bad request");
    }

    @Test
    void readsStreamIntoIrEvents() {
        var reader = adapter.streamReader();
        List<IrStreamEvent> events = new ArrayList<>();

        events.addAll(reader.read(SseEvent.event("response.created", """
                {"type":"response.created","response":{
                  "id":"resp_1","object":"response","created_at":1,"model":"gpt-5",
                  "status":"in_progress","output":[]}}
                """)));
        events.addAll(reader.read(SseEvent.event("response.output_item.added", """
                {"type":"response.output_item.added","output_index":0,
                 "item":{"type":"message","id":"msg_1","status":"in_progress",
                         "role":"assistant","content":[]}}
                """)));
        events.addAll(reader.read(SseEvent.event("response.content_part.added", """
                {"type":"response.content_part.added","item_id":"msg_1",
                 "output_index":0,"content_index":0,
                 "part":{"type":"output_text","text":"","annotations":[]}}
                """)));
        events.addAll(reader.read(SseEvent.event("response.output_text.delta", """
                {"type":"response.output_text.delta","item_id":"msg_1",
                 "output_index":0,"content_index":0,"delta":"Hi"}
                """)));
        events.addAll(reader.read(SseEvent.event("response.content_part.done", """
                {"type":"response.content_part.done","item_id":"msg_1",
                 "output_index":0,"content_index":0,
                 "part":{"type":"output_text","text":"Hi","annotations":[]}}
                """)));
        events.addAll(reader.read(SseEvent.event("response.output_item.done", """
                {"type":"response.output_item.done","output_index":0,
                 "item":{"type":"message","id":"msg_1","status":"completed",
                         "role":"assistant","content":[]}}
                """)));
        events.addAll(reader.read(SseEvent.event("response.completed", """
                {"type":"response.completed","response":{
                  "id":"resp_1","object":"response","created_at":1,"model":"gpt-5",
                  "status":"completed","output":[],
                  "usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}
                """)));

        assertThat(events.get(0)).isInstanceOf(IrStreamEvent.ResponseStart.class);
        assertThat(events.get(1)).isInstanceOf(IrStreamEvent.MessageStart.class);
        assertThat(events.get(2)).isEqualTo(
                new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT));
        assertThat(events.get(3)).isEqualTo(
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "Hi"));
        assertThat(events.get(4)).isEqualTo(new IrStreamEvent.ContentBlockStop(0));
        assertThat(events.get(5)).isInstanceOf(IrStreamEvent.UsageEvent.class);
        assertThat(events.get(6)).isEqualTo(
                new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));
    }

    @Test
    void writesStreamEventsAsResponsesSse() {
        IrRequest request = new IrRequest(
                "gpt-5", List.of(IrMessage.text(IrRole.USER, "hi")),
                true, true, 100, null, null, List.of());
        var writer = adapter.streamWriter(request);

        assertThat(writer.write(new IrStreamEvent.ResponseStart("resp_1", "gpt-5", 1)))
                .extracting(SseEvent::event).containsExactly("response.created");
        assertThat(writer.write(new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT)))
                .extracting(SseEvent::event).containsExactly("response.content_part.added");
        assertThat(writer.write(new IrStreamEvent.ContentBlockDelta(
                0, IrContentType.TEXT, "Hi")))
                .extracting(SseEvent::event).containsExactly("response.output_text.delta");
        assertThat(writer.write(new IrStreamEvent.ContentBlockStart(
                1, IrContentType.TOOL_CALL, "call_1", "lookup")))
                .extracting(SseEvent::event).containsExactly("response.output_item.added");
        assertThat(writer.write(new IrStreamEvent.ToolInputDelta(1, "{\"q\":")))
                .extracting(SseEvent::event)
                .containsExactly("response.function_call_arguments.delta");
        assertThat(writer.write(new IrStreamEvent.UsageEvent(
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM)))).isEmpty();
        assertThat(writer.write(new IrStreamEvent.ResponseCompleted(IrFinishReason.TOOL_CALLS)))
                .singleElement()
                .satisfies(event -> {
                    assertThat(event.event()).isEqualTo("response.completed");
                    assertThat(event.data()).contains("\"function_call\"");
                    assertThat(event.data()).contains("\"usage\"");
                });
    }

    @Test
    void rejectsHostedTools() {
        assertThatThrownBy(() -> adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-5","input":"hi",
                 "tools":[{"type":"web_search"}]}
                """)))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("web_search");
    }
}
