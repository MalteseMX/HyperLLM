package app.maltese.hyperllm.protocol.adapter.openai;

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
                .containsExactly(IrRole.USER, IrRole.ASSISTANT, IrRole.TOOL);
        assertThat(request.instructions()).isEqualTo("be concise");
        assertThat(request.messages().get(1).content().get(0).type())
                .isEqualTo(IrContentType.TOOL_CALL);
        assertThat(request.messages().get(2).content().get(0))
                .isInstanceOf(IrContentBlock.ToolResultBlock.class);
        assertThat(request.tools()).hasSize(1);
        assertThat(request.toolChoice()).isInstanceOf(IrToolChoice.Named.class);
        assertThat(request.parallelToolCalls()).isFalse();
        assertThat(request.state())
                .isEqualTo(new IrState("resp_0", false, true));
    }

    @Test
    void writesHistoryInstructionsWithoutHoistingToRequestScope() {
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

        assertThat(wire.has("instructions")).isFalse();
        assertThat(wire.get("input").get(0).get("role").asString()).isEqualTo("system");
        assertThat(wire.get("max_output_tokens").asInt()).isEqualTo(100);
        assertThat(wire.get("stream").asBoolean()).isTrue();
        assertThat(wire.get("store").asBoolean()).isFalse();
        assertThat(wire.get("previous_response_id").asString()).isEqualTo("resp_0");
        assertThat(wire.get("background").asBoolean()).isTrue();
        assertThat(wire.get("input")).hasSize(4);
        assertThat(wire.get("input").get(2).get("type").asString()).isEqualTo("function_call");
        assertThat(wire.get("input").get(3).get("type").asString())
                .isEqualTo("function_call_output");
        assertThat(wire.get("tool_choice").get("name").asString()).isEqualTo("lookup");
    }

    @Test
    void preservesRequestInstructionsAndOrderedHistoryIndependently() {
        var wire = JsonSupport.parse("""
                {"model":"gpt-5","instructions":"current request only",
                 "previous_response_id":"resp_previous","input":[
                  {"type":"message","role":"system","content":[
                   {"type":"input_text","text":"one"},{"type":"input_text","text":"two"}]},
                  {"type":"message","role":"developer","content":[{"type":"input_text","text":"dev"}]},
                  {"type":"message","role":"user","content":[{"type":"input_text","text":"question"}]},
                  {"type":"message","role":"system","content":[{"type":"input_text","text":"later"}]},
                  {"type":"message","role":"developer","content":[{"type":"input_text","text":"last"}]}]}
                """);
        var request = adapter.readRequest(wire);
        assertThat(request.instructions()).isEqualTo("current request only");
        assertThat(request.messages()).extracting(IrMessage::role).containsExactly(
                IrRole.SYSTEM, IrRole.DEVELOPER, IrRole.USER, IrRole.SYSTEM, IrRole.DEVELOPER);
        var written = adapter.writeRequest(request);
        assertThat(written.get("instructions")).isEqualTo(wire.get("instructions"));
        assertThat(written.get("input")).isEqualTo(wire.get("input"));
        assertThat(written.get("previous_response_id")).isEqualTo(wire.get("previous_response_id"));
    }

    @Test
    void preservesExplicitEmptyRequestInstructions() {
        var request = adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-5","instructions":"","input":"hi"}
                """));
        assertThat(request.instructions()).isEmpty();
        assertThat(request.messages()).hasSize(1);
        assertThat(adapter.writeRequest(request).get("instructions").asString()).isEmpty();
        var absent = adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-5","instructions":null,"input":"hi"}
                """));
        assertThat(absent.instructions()).isNull();
        assertThat(adapter.writeRequest(absent).has("instructions")).isFalse();
    }

    @Test
    void projectsRequestInstructionsForStatelessTargetsAndRejectsContinuation() {
        var request = adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-5","instructions":"scope","input":"hi"}
                """));
        var chat = new OpenAiChatAdapter();
        var anthropic = new app.maltese.hyperllm.protocol.adapter.anthropic.AnthropicMessagesAdapter();
        var chatWire = chat.writeRequest(request);
        assertThat(chatWire.get("messages").get(0).get("role").asString()).isEqualTo("system");
        assertThat(chatWire.get("messages").get(0).get("content").asString()).isEqualTo("scope");
        var anthropicWire = anthropic.writeRequest(request);
        assertThat(anthropicWire.get("system").get(0).get("text").asString()).isEqualTo("scope");
        assertThat(request.messages()).hasSize(1);
        var continued = adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-5","instructions":"scope","previous_response_id":"resp_0","input":"hi"}
                """));
        assertThatThrownBy(() -> chat.writeRequest(continued)).isInstanceOf(ProtocolException.class);
        assertThatThrownBy(() -> anthropic.writeRequest(continued)).isInstanceOf(ProtocolException.class);
        assertThatThrownBy(continued::messagesWithInstructions).isInstanceOf(IllegalArgumentException.class);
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
    void preservesReasoningReplayStructureIncludingEncryptedOnlyItems() {
        JsonNode input = JsonSupport.parse("""
                [{"type":"reasoning","id":"rs_1","summary":[
                   {"type":"summary_text","text":"one"},
                   {"type":"summary_text","text":"two"}],
                  "content":[{"type":"reasoning_text","text":"raw"}],
                  "encrypted_content":"opaque","status":"completed"},
                 {"type":"reasoning","id":"rs_2","summary":[],
                  "encrypted_content":"encrypted-only"}]
                """);
        var request = JsonSupport.objectNode().put("model", "gpt-5");
        request.set("input", input);

        IrRequest ir = adapter.readRequest(request);

        assertThat(ir.messages()).hasSize(2);
        assertThat(((IrContentBlock.ThinkingBlock) ir.messages().get(1).content().get(0))
                .thinking()).isEmpty();
        assertThat(adapter.writeRequest(ir).get("input")).isEqualTo(input);
        IrResponse response = new IrResponse("resp_1", "gpt-5", 1,
                ir.messages().stream().flatMap(message -> message.content().stream()).toList(),
                IrUsage.empty(UsageSource.UPSTREAM), IrFinishReason.STOP);
        assertThat(adapter.writeResponse(response).get("output")).isEqualTo(input);
    }

    @Test
    void rejectsForeignOrMissingReasoningReplayData() {
        for (IrContentBlock.ThinkingBlock block : List.of(
                new IrContentBlock.ThinkingBlock("thought", null),
                new IrContentBlock.ThinkingBlock("thought", new IrThinkingReplay.Anthropic("sig")))) {
            IrRequest request = new IrRequest("gpt-5",
                    List.of(new IrMessage(IrRole.ASSISTANT, List.of(block))),
                    false, true, null, null, null, List.of());
            assertThatThrownBy(() -> adapter.writeRequest(request))
                    .isInstanceOf(ProtocolException.class)
                    .hasMessageContaining("requires OpenAI Responses replay data");
        }
    }

    @Test
    void preservesFinalReasoningReplayAcrossStreaming() {
        var reader = adapter.streamReader();
        var request = new IrRequest("gpt-5", List.of(), true, true,
                null, null, null, List.of());
        var writer = adapter.streamWriter(request);
        List<SseEvent> wire = new ArrayList<>();
        reader.read(SseEvent.event("response.created", """
                {"type":"response.created","response":{"id":"resp_1",
                 "model":"gpt-5","created_at":1,"status":"in_progress","output":[]}}
                """)).forEach(event -> wire.addAll(writer.write(event)));
        var expected = JsonSupport.parse("""
                [{"type":"reasoning","id":"rs_original","summary":[
                    {"type":"summary_text","text":"first"},
                    {"type":"summary_text","text":"second"}],
                  "content":[{"type":"reasoning_text","text":"raw"}],
                  "encrypted_content":"final_cipher","status":"completed"},
                 {"type":"reasoning","id":"rs_empty","summary":[],
                  "encrypted_content":"opaque_only","status":"completed"}]
                """);
        for (int i = 0; i < expected.size(); i++) {
            var finalItem = expected.get(i);
            var addedItem = finalItem.deepCopy();
            ((tools.jackson.databind.node.ObjectNode) addedItem).putArray("summary");
            ((tools.jackson.databind.node.ObjectNode) addedItem).put("encrypted_content", "provisional");
            ((tools.jackson.databind.node.ObjectNode) addedItem).put("status", "in_progress");
            var added = JsonSupport.objectNode().put("type", "response.output_item.added")
                    .put("output_index", i);
            added.set("item", addedItem);
            reader.read(SseEvent.event("response.output_item.added", JsonSupport.write(added)))
                    .forEach(event -> wire.addAll(writer.write(event)));
            var done = JsonSupport.objectNode().put("type", "response.output_item.done")
                    .put("output_index", i);
            done.set("item", finalItem);
            var events = reader.read(SseEvent.event("response.output_item.done", JsonSupport.write(done)));
            assertThat(events.getFirst()).isInstanceOf(IrStreamEvent.ThinkingBlockCompleted.class);
            events.forEach(event -> wire.addAll(writer.write(event)));
        }
        wire.addAll(writer.write(new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP)));
        assertThat(JsonSupport.parse(wire.getLast().data()).get("response").get("output")).isEqualTo(expected);
        assertThat(wire.stream().filter(event -> "response.output_item.done".equals(event.event()))
                .map(event -> JsonSupport.parse(event.data()).get("item")).toList())
                .containsExactly(expected.get(0), expected.get(1));
    }

    @Test
    void rejectsForeignOrUnfinishedStreamReplay() {
        var request = new IrRequest("gpt-5", List.of(), true, true,
                null, null, null, List.of());
        var writer = adapter.streamWriter(request);
        writer.write(new IrStreamEvent.ResponseStart("resp_1", "gpt-5", 1));
        assertThatThrownBy(() -> writer.write(new IrStreamEvent.ContentBlockStart(
                0, IrContentType.THINKING, null, null, new IrThinkingReplay.Anthropic("sig"))))
                .isInstanceOf(ProtocolException.class);
        writer.write(new IrStreamEvent.ContentBlockStart(1, IrContentType.THINKING, null, null,
                new IrThinkingReplay.OpenAiResponses("rs_1", List.of(), null, "partial", "in_progress")));
        assertThatThrownBy(() -> writer.write(new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP)))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("final replay data");
    }

    @Test
    void preservesMixedAssistantOrderInRequestsAndResponses() {
        var first = IrContentBlock.ThinkingBlock.responses(new IrThinkingReplay.OpenAiResponses(
                "rs_first", List.of("one", "two"), null, "cipher_1", "completed"));
        var empty = IrContentBlock.ThinkingBlock.responses(new IrThinkingReplay.OpenAiResponses(
                "rs_empty", List.of(), null, "cipher_2", "completed"));
        List<IrContentBlock> blocks = List.of(first,
                new IrContentBlock.TextBlock("before"), new IrContentBlock.RefusalBlock("deny"),
                empty, new IrContentBlock.ToolCallBlock("call_1", "lookup", JsonSupport.parse("{}")),
                new IrContentBlock.TextBlock("after"),
                new IrContentBlock.ToolCallBlock("call_2", "lookup", JsonSupport.parse("{}")),
                new IrContentBlock.TextBlock(""));
        var request = new IrRequest("gpt-5", List.of(new IrMessage(IrRole.ASSISTANT, blocks)),
                false, true, null, null, null, List.of());
        var requestWire = adapter.writeRequest(request);
        var input = requestWire.get("input");
        assertThat(input).extracting(item -> item.get("type").asString()).containsExactly(
                "reasoning", "message", "reasoning", "function_call", "message", "function_call", "message");
        assertThat(input.get(0).get("id").asString()).isEqualTo("rs_first");
        assertThat(input.get(1).get("content")).extracting(part -> part.get("type").asString())
                .containsExactly("output_text", "refusal");
        assertThat(input.get(1).get("content").get(0).get("text").asString()).isEqualTo("before");
        assertThat(input.get(2).get("summary")).isEmpty();
        assertThat(input.get(2).get("encrypted_content").asString()).isEqualTo("cipher_2");
        assertThat(input.get(3).get("call_id").asString()).isEqualTo("call_1");
        assertThat(input.get(4).get("content").get(0).get("text").asString()).isEqualTo("after");
        assertThat(input.get(5).get("call_id").asString()).isEqualTo("call_2");
        assertThat(input.get(6).get("content").get(0).get("text").asString()).isEmpty();
        assertThat(adapter.readRequest(requestWire).messages().stream()
                .flatMap(message -> message.content().stream()).toList()).containsExactlyElementsOf(blocks);

        var response = new IrResponse("resp_1", "gpt-5", 1, blocks,
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM), IrFinishReason.TOOL_CALLS);
        var responseWire = adapter.writeResponse(response);
        var output = responseWire.get("output");
        assertThat(output).extracting(item -> item.get("type").asString()).containsExactly(
                "reasoning", "message", "reasoning", "function_call", "message", "function_call", "message");
        assertThat(output.get(0)).isEqualTo(input.get(0));
        assertThat(output.get(2)).isEqualTo(input.get(2));
        assertThat(output.get(1).get("content")).isEqualTo(input.get(1).get("content"));
        assertThat(output.get(4).get("content")).isEqualTo(input.get(4).get("content"));
        assertThat(output.get(6).get("content")).isEqualTo(input.get(6).get("content"));
        assertThat(output.get(1).get("id")).isNotEqualTo(output.get(4).get("id"));
        assertThat(adapter.readResponse(responseWire).content()).containsExactlyElementsOf(blocks);
    }

    @Test
    void preservesTextMessageBoundariesAroundStandaloneItems() {
        var request = adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-5","input":[
                 {"type":"message","role":"assistant","content":[{"type":"output_text","text":"a","annotations":[]}]},
                 {"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"cipher"},
                 {"type":"message","role":"assistant","content":[{"type":"output_text","text":"b","annotations":[]}]},
                 {"type":"message","role":"assistant","content":[{"type":"output_text","text":"c","annotations":[]}]}]}
                """));
        var input = adapter.writeRequest(request).get("input");
        assertThat(input).extracting(item -> item.get("type").asString())
                .containsExactly("message", "reasoning", "message", "message");
        assertThat(input.get(2).get("content").get(0).get("text").asString()).isEqualTo("b");
        assertThat(input.get(3).get("content").get(0).get("text").asString()).isEqualTo("c");
    }

    @Test
    void preservesStreamOrderIndexesAndItemIdentity() {
        var request = new IrRequest("gpt-5", List.of(), true, true, null, null, null, List.of());
        var replay = new IrThinkingReplay.OpenAiResponses(
                "rs_original", List.of("reason"), null, "final_cipher", "completed");
        List<IrStreamEvent> events = List.of(
                new IrStreamEvent.ResponseStart("resp_1", "gpt-5", 1),
                new IrStreamEvent.ContentBlockStart(0, IrContentType.THINKING, null, null,
                        new IrThinkingReplay.OpenAiResponses("rs_original", List.of(), null, "partial", "in_progress")),
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.THINKING, "reason"),
                new IrStreamEvent.ThinkingBlockCompleted(0, IrContentBlock.ThinkingBlock.responses(replay)),
                new IrStreamEvent.ContentBlockStop(0),
                new IrStreamEvent.ContentBlockStart(1, IrContentType.TEXT),
                new IrStreamEvent.ContentBlockDelta(1, IrContentType.TEXT, "before"),
                new IrStreamEvent.ContentBlockStop(1),
                new IrStreamEvent.ContentBlockStart(2, IrContentType.REFUSAL),
                new IrStreamEvent.ContentBlockDelta(2, IrContentType.REFUSAL, "deny"),
                new IrStreamEvent.ContentBlockStop(2),
                new IrStreamEvent.ContentBlockStart(3, IrContentType.TOOL_CALL, "call_1", "lookup"),
                new IrStreamEvent.ToolInputDelta(3, "{}"),
                new IrStreamEvent.ContentBlockStop(3),
                new IrStreamEvent.ContentBlockStart(4, IrContentType.TEXT),
                new IrStreamEvent.ContentBlockStop(4),
                new IrStreamEvent.ContentBlockStart(5, IrContentType.THINKING),
                new IrStreamEvent.ContentBlockDelta(5, IrContentType.THINKING, "generated"),
                new IrStreamEvent.ContentBlockStop(5),
                new IrStreamEvent.ContentBlockStart(6, IrContentType.TEXT),
                new IrStreamEvent.ContentBlockDelta(6, IrContentType.TEXT, "end"),
                new IrStreamEvent.ContentBlockStop(6),
                new IrStreamEvent.UsageEvent(new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM)),
                new IrStreamEvent.ResponseCompleted(IrFinishReason.TOOL_CALLS));
        var writer = adapter.streamWriter(request);
        var wire = events.stream().flatMap(event -> writer.write(event).stream()).toList();
        var output = JsonSupport.parse(wire.getLast().data()).get("response").get("output");
        assertThat(output).extracting(item -> item.get("type").asString()).containsExactly(
                "reasoning", "message", "function_call", "message", "reasoning", "message");
        assertThat(output.get(0).get("id").asString()).isEqualTo("rs_original");
        assertThat(output.get(0).get("encrypted_content").asString()).isEqualTo("final_cipher");
        assertThat(output.get(1).get("content")).extracting(part -> part.get("type").asString())
                .containsExactly("output_text", "refusal");
        assertThat(output.get(3).get("content").get(0).get("text").asString()).isEmpty();
        assertThat(output.get(4).get("summary").get(0).get("text").asString()).isEqualTo("generated");
        assertThat(output.get(5).get("content").get(0).get("text").asString()).isEqualTo("end");
        for (var event : wire) {
            var data = JsonSupport.parse(event.data());
            assertThat(data.get("type").asString()).isEqualTo(event.event());
            if (data.has("item_id")) {
                assertThat(data.get("item_id")).isEqualTo(output.get(data.get("output_index").asInt()).get("id"));
            }
        }
        var reader = adapter.streamReader();
        var decoded = wire.stream().flatMap(event -> reader.read(event).stream()).toList();
        assertThat(decoded.getLast()).isInstanceOf(IrStreamEvent.ResponseCompleted.class);
        assertThat(decoded.stream().filter(IrStreamEvent.ThinkingBlockCompleted.class::isInstance)
                .map(IrStreamEvent.ThinkingBlockCompleted.class::cast).map(event -> event.block().replay()).toList())
                .contains(replay);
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
                .extracting(SseEvent::event).containsExactly(
                        "response.output_item.added", "response.content_part.added");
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
        assertThat(writer.write(new IrStreamEvent.ResponseCompleted(IrFinishReason.TOOL_CALLS)).getLast())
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
