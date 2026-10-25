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

class OpenAiChatAdapterTest {

    private final OpenAiChatAdapter adapter = new OpenAiChatAdapter();

    @Test
    void readsRequestWithImageToolsAndStreamUsage() {
        JsonNode wire = JsonSupport.parse("""
                {
                  "model":"gpt-test",
                  "messages":[
                    {"role":"system","content":"be concise"},
                    {"role":"user","content":[
                      {"type":"text","text":"describe"},
                      {"type":"image_url","image_url":{
                        "url":"data:image/png;base64,aGVsbG8=","detail":"high"}}
                    ]}
                  ],
                  "max_completion_tokens":128,
                  "temperature":0.2,
                  "top_p":0.9,
                  "stop":"END",
                  "stream":true,
                  "stream_options":{"include_usage":true},
                  "tools":[{"type":"function","function":{
                    "name":"lookup","description":"look up",
                    "parameters":{"type":"object"},"strict":true}}],
                  "tool_choice":{"type":"function","function":{"name":"lookup"}},
                  "parallel_tool_calls":false
                }
                """);

        IrRequest request = adapter.readRequest(wire);

        assertThat(request.model()).isEqualTo("gpt-test");
        assertThat(request.maxTokens()).isEqualTo(128);
        assertThat(request.stream()).isTrue();
        assertThat(request.includeUsage()).isTrue();
        assertThat(request.stop()).containsExactly("END");
        assertThat(request.messages()).hasSize(2);
        assertThat(request.messages().get(1).content()).extracting(IrContentBlock::type)
                .containsExactly(IrContentType.TEXT, IrContentType.IMAGE);
        assertThat(request.tools()).hasSize(1);
        assertThat(request.toolChoice())
                .isInstanceOf(IrToolChoice.Named.class);
        assertThat(request.parallelToolCalls()).isFalse();
    }

    @Test
    void readsAssistantToolCallsAndToolResultMessages() {
        JsonNode wire = JsonSupport.parse("""
                {
                  "model":"gpt-test",
                  "messages":[
                    {"role":"assistant","content":null,"tool_calls":[
                      {"id":"call_1","type":"function","function":{
                        "name":"lookup","arguments":"{\\"q\\":\\"x\\"}"}}
                    ]},
                    {"role":"tool","tool_call_id":"call_1","content":"ok"}
                  ]
                }
                """);

        IrRequest request = adapter.readRequest(wire);

        assertThat(request.messages()).hasSize(2);
        assertThat(request.messages().get(0).content().get(0).type())
                .isEqualTo(IrContentType.TOOL_CALL);
        assertThat(request.messages().get(1).role()).isEqualTo(IrRole.TOOL);
        assertThat(request.messages().get(1).content().get(0))
                .isInstanceOf(IrContentBlock.ToolResultBlock.class);
    }

    @Test
    void expandsGroupedToolResultsInOrder() {
        IrRequest request = new IrRequest("gpt-test", List.of(
                new IrMessage(IrRole.TOOL, List.of(
                        new IrContentBlock.ToolResultBlock("call_2",
                                List.of(new IrContentBlock.TextBlock("second")), false),
                        new IrContentBlock.ToolResultBlock("call_1",
                                List.of(new IrContentBlock.TextBlock("first")), false))),
                IrMessage.text(IrRole.USER, "continue")),
                false, true, null, null, null, List.of());

        JsonNode messages = adapter.writeRequest(request).get("messages");

        assertThat(messages).hasSize(3);
        assertThat(messages.get(0).get("role").asString()).isEqualTo("tool");
        assertThat(messages.get(0).get("tool_call_id").asString()).isEqualTo("call_2");
        assertThat(messages.get(1).get("tool_call_id").asString()).isEqualTo("call_1");
        assertThat(messages.get(2).get("content").asString()).isEqualTo("continue");
    }

    @Test
    void writesRequestWithForcedStreamUsage() {
        IrRequest request = new IrRequest(
                "gpt-test",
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
                false,
                256,
                0.1,
                null,
                List.of(),
                List.of(new IrTool(
                        "lookup", "look up", JsonSupport.parse("{\"type\":\"object\"}"), true)),
                IrToolChoice.auto(),
                null);

        JsonNode wire = adapter.writeRequest(request);

        assertThat(wire.get("max_completion_tokens").asInt()).isEqualTo(256);
        assertThat(wire.get("stream").asBoolean()).isTrue();
        assertThat(wire.get("stream_options").get("include_usage").asBoolean()).isTrue();
        assertThat(wire.get("tools").get(0).get("function").get("strict").asBoolean()).isTrue();
        assertThat(wire.get("messages").get(2).get("content").isNull()).isTrue();
        assertThat(wire.get("messages").get(2).get("tool_calls").get(0).get("id").asString())
                .isEqualTo("call_1");
        assertThat(wire.get("messages").get(3).get("role").asString()).isEqualTo("tool");
    }

    @Test
    void readsResponseWithTextToolCallsAndUsage() {
        JsonNode wire = JsonSupport.parse("""
                {
                  "id":"chatcmpl-1","object":"chat.completion","created":1,
                  "model":"gpt-test",
                  "choices":[{"index":0,"message":{
                    "role":"assistant","content":"hello",
                    "tool_calls":[{"id":"call_1","type":"function","function":{
                      "name":"lookup","arguments":"{\\"q\\":\\"x\\"}"}}],
                    "refusal":null
                  },"finish_reason":"tool_calls","logprobs":null}],
                  "usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15,
                    "prompt_tokens_details":{"cached_tokens":2},
                    "completion_tokens_details":{"reasoning_tokens":1}}
                }
                """);

        IrResponse response = adapter.readResponse(wire);

        assertThat(response.finishReason()).isEqualTo(IrFinishReason.TOOL_CALLS);
        assertThat(response.content()).extracting(IrContentBlock::type)
                .containsExactly(IrContentType.TEXT, IrContentType.TOOL_CALL);
        assertThat(response.usage()).isEqualTo(new IrUsage(
                10, 5, 2, 0, 1, UsageSource.UPSTREAM));
    }

    @Test
    void writesResponse() {
        IrResponse response = new IrResponse(
                "chatcmpl-1", "gpt-test", 1,
                List.of(
                        new IrContentBlock.TextBlock("hello"),
                        new IrContentBlock.ToolCallBlock(
                                "call_1", "lookup", JsonSupport.parse("{\"q\":\"x\"}"))),
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM),
                IrFinishReason.TOOL_CALLS);

        JsonNode wire = adapter.writeResponse(response);

        assertThat(wire.get("object").asString()).isEqualTo("chat.completion");
        assertThat(wire.get("choices").get(0).get("message").get("content").asString())
                .isEqualTo("hello");
        assertThat(wire.get("choices").get(0).get("message").get("tool_calls").get(0)
                .get("function").get("arguments").asString()).isEqualTo("{\"q\":\"x\"}");
        assertThat(wire.get("choices").get(0).get("finish_reason").asString())
                .isEqualTo("tool_calls");
    }

    @Test
    void readsErrorWithNullCode() {
        var error = adapter.readError(JsonSupport.parse("""
                {"error":{"message":"slow down","type":"rate_limit_error",
                          "param":null,"code":null}}
                """));

        assertThat(error.type()).isEqualTo(IrErrorType.RATE_LIMIT);
        assertThat(error.retryable()).isTrue();
        assertThat(error.message()).isEqualTo("slow down");
    }

    @Test
    void readsStreamIntoIrEvents() {
        var reader = adapter.streamReader();
        List<IrStreamEvent> events = new ArrayList<>();

        events.addAll(reader.read(SseEvent.message("""
                {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,
                 "model":"gpt-test","choices":[{"index":0,
                 "delta":{"role":"assistant","content":"Hi"},"finish_reason":null}]}
                """)));
        events.addAll(reader.read(SseEvent.message("""
                {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,
                 "model":"gpt-test","choices":[{"index":0,
                 "delta":{"content":" there"},"finish_reason":null}]}
                """)));
        events.addAll(reader.read(SseEvent.message("""
                {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,
                 "model":"gpt-test","choices":[{"index":0,
                 "delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function",
                   "function":{"name":"lookup","arguments":""}}]},"finish_reason":null}]}
                """)));
        events.addAll(reader.read(SseEvent.message("""
                {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,
                 "model":"gpt-test","choices":[{"index":0,
                 "delta":{"tool_calls":[{"index":0,
                   "function":{"arguments":"{\\"q\\":"}}]},"finish_reason":null}]}
                """)));
        events.addAll(reader.read(SseEvent.message("""
                {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,
                 "model":"gpt-test","choices":[{"index":0,"delta":{},
                 "finish_reason":"tool_calls"}]}
                """)));
        events.addAll(reader.read(SseEvent.message("""
                {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,
                 "model":"gpt-test","choices":[],
                 "usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}
                """)));
        events.addAll(reader.read(SseEvent.message("[DONE]")));

        assertThat(events.get(0)).isInstanceOf(IrStreamEvent.ResponseStart.class);
        assertThat(events.get(1)).isInstanceOf(IrStreamEvent.MessageStart.class);
        assertThat(events.get(2)).isEqualTo(
                new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT));
        assertThat(events.get(3)).isEqualTo(
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "Hi"));
        assertThat(events.get(4)).isEqualTo(
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, " there"));
        assertThat(events.get(5)).isEqualTo(new IrStreamEvent.ContentBlockStop(0));
        assertThat(events.get(6)).isEqualTo(
                new IrStreamEvent.ContentBlockStart(1, IrContentType.TOOL_CALL,
                        "call_1", "lookup"));
        assertThat(events.get(7)).isEqualTo(
                new IrStreamEvent.ToolInputDelta(1, "{\"q\":"));
        assertThat(events.get(8)).isEqualTo(new IrStreamEvent.ContentBlockStop(1));
        assertThat(events.get(9)).isInstanceOf(IrStreamEvent.UsageEvent.class);
        assertThat(events.get(10)).isEqualTo(
                new IrStreamEvent.ResponseCompleted(IrFinishReason.TOOL_CALLS));
    }

    @Test
    void writesStreamEventsAsChatChunks() {
        IrRequest request = new IrRequest(
                "gpt-test", List.of(IrMessage.text(IrRole.USER, "hi")),
                true, true, 100, null, null, List.of());
        var writer = adapter.streamWriter(request);

        assertThat(writer.write(new IrStreamEvent.ResponseStart("chatcmpl-1", "gpt-test", 1)))
                .singleElement()
                .satisfies(event -> assertThat(event.data()).contains("\"role\":\"assistant\""));
        assertThat(writer.write(new IrStreamEvent.ContentBlockStart(0, IrContentType.TEXT)))
                .isEmpty();
        assertThat(writer.write(new IrStreamEvent.ContentBlockDelta(
                0, IrContentType.TEXT, "Hi")))
                .singleElement()
                .satisfies(event -> assertThat(event.data()).contains("\"content\":\"Hi\""));
        assertThat(writer.write(new IrStreamEvent.ContentBlockStart(
                1, IrContentType.TOOL_CALL, "call_1", "lookup")))
                .singleElement()
                .satisfies(event -> assertThat(event.data()).contains("\"id\":\"call_1\""));
        assertThat(writer.write(new IrStreamEvent.ToolInputDelta(1, "{\"q\":")))
                .singleElement()
                .satisfies(event -> assertThat(event.data()).contains("\"arguments\":\"{\\\"q\\\":\""));
        assertThat(writer.write(new IrStreamEvent.UsageEvent(
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM)))).isEmpty();
        assertThat(writer.write(new IrStreamEvent.ResponseCompleted(IrFinishReason.TOOL_CALLS)))
                .hasSize(3)
                .satisfies(events -> {
                    assertThat(events.get(0).data()).contains("\"finish_reason\":\"tool_calls\"");
                    assertThat(events.get(1).data()).contains("\"usage\"");
                    assertThat(events.get(2).data()).isEqualTo("[DONE]");
                });
    }

    @Test
    void omitsUsageWhenDownstreamDidNotRequestIt() {
        IrRequest request = new IrRequest(
                "gpt-test", List.of(IrMessage.text(IrRole.USER, "hi")),
                true, false, 100, null, null, List.of());
        var writer = adapter.streamWriter(request);

        writer.write(new IrStreamEvent.ResponseStart("chatcmpl-1", "gpt-test", 1));
        writer.write(new IrStreamEvent.UsageEvent(
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM)));
        var events = writer.write(
                new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));

        assertThat(events).hasSize(2);
        assertThat(events).noneMatch(event -> event.data().contains("\"usage\""));
        assertThat(events.get(1).data()).isEqualTo("[DONE]");
    }

    @Test
    void rejectsUnknownRequestFields() {
        assertThatThrownBy(() -> adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-test","messages":[{"role":"user","content":"hi"}],"n":2}
                """)))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("unknown field 'n'");
    }
}
