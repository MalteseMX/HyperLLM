package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.adapter.anthropic.AnthropicMessagesAdapter;
import app.maltese.hyperllm.protocol.adapter.openai.OpenAiChatAdapter;
import app.maltese.hyperllm.protocol.adapter.openai.OpenAiResponsesAdapter;
import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

import java.nio.charset.StandardCharsets;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class StreamingRequestReaderTest {

    private final AnthropicMessagesAdapter anthropic = new AnthropicMessagesAdapter();
    private final OpenAiChatAdapter chat = new OpenAiChatAdapter();
    private final OpenAiResponsesAdapter responses = new OpenAiResponsesAdapter();

    @Test
    void anthropicStreamingReaderMatchesDomReaderAcrossComplexAndReorderedInputs() {
        List<String> payloads = List.of(
                """
                {
                  "messages": [
                    {"content": [{"text": "hello\\n世界🚀", "type": "text"}], "role": "user"},
                    {"role": "assistant", "content": [
                      {"thinking": "step 1", "signature": "sig-1", "type": "thinking"},
                      {"id": "toolu_1", "input": {"city": "NYC"}, "name": "weather", "type": "tool_use"}
                    ]},
                    {"role": "user", "content": [
                      {"content": "sunny", "is_error": false, "tool_use_id": "toolu_1", "type": "tool_result"},
                      {"text": "continue", "type": "text"}
                    ]}
                  ],
                  "tool_choice": {"disable_parallel_tool_use": true, "name": "weather", "type": "tool"},
                  "tools": [{"description": "get weather", "input_schema": {"type": "object"}, "name": "weather"}],
                  "system": [{"text": "be concise", "type": "text"}],
                  "stop_sequences": ["END"],
                  "temperature": 0.5,
                  "top_p": 0.9,
                  "stream": true,
                  "max_tokens": 256,
                  "model": "claude-3-7-sonnet"
                }
                """,
                """
                {
                  "model": "claude-3-7-sonnet",
                  "system": "plain string system",
                  "messages": [
                    {"role": "user", "content": "plain string user"},
                    {"role": "user", "content": [
                      {"type": "image", "source": {"type": "url", "url": "https://example.com/a.png"}},
                      {"type": "document", "title": "doc.pdf", "source": {"type": "file", "file_id": "file_1"}}
                    ]}
                  ]
                }
                """
        );

        for (String payload : payloads) {
            byte[] bytes = payload.getBytes(StandardCharsets.UTF_8);
            IrRequest dom = anthropic.readRequest(JsonSupport.parse(bytes));
            IrRequest streamed = anthropic.readRequest(bytes);
            assertThat(streamed).isEqualTo(dom);
            assertThat(anthropic.writeRequest(streamed)).isEqualTo(anthropic.writeRequest(dom));
        }

        // Cross-protocol Anthropic -> Chat (without thinking blocks)
        byte[] crossBytes = """
                {
                  "messages": [
                    {"content": [{"text": "hello\\n世界🚀", "type": "text"}], "role": "user"},
                    {"role": "assistant", "content": [
                      {"id": "toolu_1", "input": {"city": "NYC"}, "name": "weather", "type": "tool_use"}
                    ]},
                    {"role": "user", "content": [
                      {"content": "sunny", "is_error": false, "tool_use_id": "toolu_1", "type": "tool_result"},
                      {"text": "continue", "type": "text"}
                    ]}
                  ],
                  "system": [{"text": "be concise", "type": "text"}],
                  "stream": true,
                  "max_tokens": 256,
                  "model": "claude-3-7-sonnet"
                }
                """.getBytes(StandardCharsets.UTF_8);
        assertThat(chat.writeRequest(anthropic.readRequest(crossBytes)))
                .isEqualTo(chat.writeRequest(anthropic.readRequest(JsonSupport.parse(crossBytes))));
    }

    @Test
    void openAiChatStreamingReaderMatchesDomReaderAcrossComplexAndReorderedInputs() {
        List<String> payloads = List.of(
                """
                {
                  "stream_options": {"include_usage": true},
                  "stream": true,
                  "parallel_tool_calls": false,
                  "tool_choice": {"function": {"name": "calc"}, "type": "function"},
                  "tools": [{"function": {"description": "math", "name": "calc", "parameters": {"type": "object"}, "strict": true}, "type": "function"}],
                  "stop": ["DONE", "STOP"],
                  "max_completion_tokens": 512,
                  "temperature": 0.7,
                  "top_p": 0.8,
                  "messages": [
                    {"content": "sys prompt", "role": "system"},
                    {"content": [{"text": "part A ", "type": "text"}, {"text": "part B", "type": "text"}], "role": "user"},
                    {"content": null, "tool_calls": [{"function": {"arguments": "{\\"x\\":1}", "name": "calc"}, "id": "call_1", "type": "function"}], "role": "assistant"},
                    {"content": "2", "tool_call_id": "call_1", "role": "tool"},
                    {"content": "final", "refusal": null, "role": "assistant"}
                  ],
                  "model": "gpt-4o"
                }
                """,
                """
                {
                  "model": "gpt-4o",
                  "stop": "SINGLE",
                  "max_tokens": 64,
                  "messages": [
                    {"role": "developer", "content": "dev rule"},
                    {"role": "user", "content": [
                      {"type": "image_url", "image_url": {"url": "https://example.com/a.png", "detail": "high"}},
                      {"type": "file", "file": {"file_id": "file_1", "filename": "a.txt"}}
                    ]}
                  ]
                }
                """
        );

        for (String payload : payloads) {
            byte[] bytes = payload.getBytes(StandardCharsets.UTF_8);
            IrRequest dom = chat.readRequest(JsonSupport.parse(bytes));
            IrRequest streamed = chat.readRequest(bytes);
            assertThat(streamed).isEqualTo(dom);
            assertThat(chat.writeRequest(streamed)).isEqualTo(chat.writeRequest(dom));
        }

        // Cross-protocol Chat -> Responses (without stop sequences)
        byte[] crossBytes = """
                {
                  "model": "gpt-4o",
                  "stream": true,
                  "max_completion_tokens": 128,
                  "messages": [
                    {"role": "system", "content": "sys"},
                    {"role": "user", "content": [{"text": "part A ", "type": "text"}, {"text": "part B", "type": "text"}]}
                  ]
                }
                """.getBytes(StandardCharsets.UTF_8);
        assertThat(responses.writeRequest(chat.readRequest(crossBytes)))
                .isEqualTo(responses.writeRequest(chat.readRequest(JsonSupport.parse(crossBytes))));
    }

    @Test
    void openAiResponsesStreamingReaderMatchesDomReaderAcrossComplexAndReorderedInputs() {
        List<String> payloads = List.of(
                """
                {
                  "input": "hello responses",
                  "instructions": "be helpful",
                  "stream": true,
                  "max_output_tokens": 128,
                  "model": "gpt-5"
                }
                """,
                """
                {
                  "parallel_tool_calls": true,
                  "tool_choice": {"name": "lookup", "type": "function"},
                  "tools": [{"description": "find", "name": "lookup", "parameters": {"type": "object"}, "strict": false, "type": "function"}],
                  "instructions": "",
                  "store": false,
                  "input": [
                    {"content": [{"text": "dev", "type": "input_text"}], "role": "developer", "type": "message"},
                    {"content": "user msg", "role": "user"},
                    {
                      "content": [{"text": "raw reason", "type": "reasoning_text"}],
                      "encrypted_content": "enc-blob",
                      "id": "rs_1",
                      "status": "completed",
                      "summary": [{"text": "sum", "type": "summary_text"}],
                      "type": "reasoning"
                    },
                    {"arguments": "{\\"q\\":\\"x\\"}", "call_id": "fc_1", "name": "lookup", "type": "function_call"},
                    {"call_id": "fc_1", "output": "result text", "type": "function_call_output"},
                    {"content": [{"annotations": [], "text": "done", "type": "output_text"}, {"refusal": "nope", "type": "refusal"}], "role": "assistant", "type": "message"}
                  ],
                  "model": "gpt-5"
                }
                """
        );

        for (String payload : payloads) {
            byte[] bytes = payload.getBytes(StandardCharsets.UTF_8);
            IrRequest dom = responses.readRequest(JsonSupport.parse(bytes));
            IrRequest streamed = responses.readRequest(bytes);
            assertThat(streamed).isEqualTo(dom);
            assertThat(responses.writeRequest(streamed)).isEqualTo(responses.writeRequest(dom));
        }
    }

    @Test
    void crossProtocol400KbAnthropicToOpenAiChatNeverMaterializesPromptString() {
        String largePrompt = "Prompt line with 中文, 🚀, \"quotes\", and \\\\slashes\\\\.\\n".repeat(7_000);
        String json = "{\"model\":\"bench\",\"max_tokens\":1000,\"stream\":true,\"messages\":[{\"role\":\"user\",\"content\":"
                + JsonSupport.write(JsonSupport.mapper().valueToTree(largePrompt))
                + "}]}";
        byte[] inboundBytes = json.getBytes(StandardCharsets.UTF_8);

        IrRequest ir = anthropic.readRequest(inboundBytes);
        IrContentBlock.TextBlock block = (IrContentBlock.TextBlock) ir.messages().get(0).content().get(0);
        assertThat(block.jsonText().isRawUtf8()).isTrue();
        assertThat(block.jsonText().isMaterialized()).isFalse();

        JsonSupport.ByteSlice outbound = JsonSupport.writeToSlice(
                inboundBytes.length + 1024, gen -> chat.writeRequest(ir, gen));

        // Still never decoded to UTF-16 String even after full cross-protocol serialization!
        assertThat(block.jsonText().isMaterialized()).isFalse();

        JsonNode domOutbound = chat.writeRequest(anthropic.readRequest(JsonSupport.parse(inboundBytes)));
        JsonNode streamedOutbound = JsonSupport.parse(outbound.toByteArray());
        assertThat(streamedOutbound).isEqualTo(domOutbound);
    }

    @Test
    void streamingReadersEnforceStrictValidationParity() {
        List<String> invalidAnthropic = List.of(
                "{}",
                "{\"model\":\"m\",\"messages\":[],\"unknown\":1}",
                "{\"model\":\"m\",\"messages\":[]}",
                "{\"model\":\"m\",\"max_tokens\":null,\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}",
                "{\"model\":\"m\",\"messages\":[{\"role\":\"user\",\"content\":[{\"type\":\"text\",\"text\":\"a\",\"extra\":1}]}]}",
                "{\"model\":\"m\",\"messages\":[{\"role\":\"user\",\"content\":[{\"type\":\"redacted_thinking\"}]}]}",
                "{\"model\":\"m\",\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}],\"tool_choice\":{\"type\":\"any\"}}"
        );
        for (String bad : invalidAnthropic) {
            byte[] bytes = bad.getBytes(StandardCharsets.UTF_8);
            assertThatThrownBy(() -> anthropic.readRequest(JsonSupport.parse(bytes)))
                    .isInstanceOf(ProtocolException.class);
            assertThatThrownBy(() -> anthropic.readRequest(bytes))
                    .isInstanceOf(ProtocolException.class);
        }

        List<String> invalidChat = List.of(
                "{\"model\":\"m\",\"messages\":[{\"role\":\"user\",\"content\":null}]}",
                "{\"model\":\"m\",\"max_tokens\":10,\"max_completion_tokens\":20,\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}",
                "{\"model\":\"m\",\"messages\":[{\"role\":\"assistant\",\"content\":\"hi\",\"tool_call_id\":\"c1\"}]}",
                "{\"model\":\"m\",\"messages\":[{\"role\":\"tool\",\"tool_call_id\":\"c1\",\"content\":\"ok\",\"refusal\":\"no\"}]}",
                "{\"model\":\"m\",\"messages\":[{\"role\":\"user\",\"content\":[{\"type\":\"text\",\"text\":\"hi\",\"file\":{}}]}]}",
                "{\"model\":\"m\",\"stream_options\":{\"unknown\":true},\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}"
        );
        for (String bad : invalidChat) {
            byte[] bytes = bad.getBytes(StandardCharsets.UTF_8);
            assertThatThrownBy(() -> chat.readRequest(JsonSupport.parse(bytes)))
                    .isInstanceOf(ProtocolException.class);
            assertThatThrownBy(() -> chat.readRequest(bytes))
                    .isInstanceOf(ProtocolException.class);
        }

        List<String> invalidResponses = List.of(
                "{\"model\":\"m\"}",
                "{\"model\":\"m\",\"input\":null}",
                "{\"model\":\"m\",\"input\":[{\"type\":\"message\",\"role\":\"user\",\"content\":\"hi\",\"call_id\":\"x\"}]}",
                "{\"model\":\"m\",\"input\":[{\"type\":\"web_search_call\"}]}",
                "{\"model\":\"m\",\"input\":[{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"hi\",\"annotations\":[]}]}]}"
        );
        for (String bad : invalidResponses) {
            byte[] bytes = bad.getBytes(StandardCharsets.UTF_8);
            assertThatThrownBy(() -> responses.readRequest(JsonSupport.parse(bytes)))
                    .isInstanceOf(ProtocolException.class);
            assertThatThrownBy(() -> responses.readRequest(bytes))
                    .isInstanceOf(ProtocolException.class);
        }
    }
}
