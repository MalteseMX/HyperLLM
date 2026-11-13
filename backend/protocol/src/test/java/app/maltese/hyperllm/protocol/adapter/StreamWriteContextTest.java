package app.maltese.hyperllm.protocol.adapter;

import app.maltese.hyperllm.protocol.adapter.anthropic.AnthropicMessagesAdapter;
import app.maltese.hyperllm.protocol.adapter.openai.OpenAiChatAdapter;
import app.maltese.hyperllm.protocol.adapter.openai.OpenAiResponsesAdapter;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;
import app.maltese.hyperllm.protocol.sse.SseEvent;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

import java.lang.reflect.Field;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

class StreamWriteContextTest {

    @Test
    void streamWritersDoNotRetainIrRequest() {
        IrRequest request = new IrRequest(
                "gpt-4o",
                List.of(IrMessage.text(IrRole.USER, "x".repeat(1024))),
                true,
                true,
                128,
                null,
                null,
                List.of());

        List<ProtocolAdapter> adapters = List.of(
                new AnthropicMessagesAdapter(),
                new OpenAiChatAdapter(),
                new OpenAiResponsesAdapter());

        for (ProtocolAdapter adapter : adapters) {
            ProtocolStreamWriter writer = adapter.streamWriter(request);
            for (Field field : writer.getClass().getDeclaredFields()) {
                assertThat(field.getType())
                        .as("writer %s field %s must not retain IrRequest",
                                writer.getClass().getSimpleName(), field.getName())
                        .isNotEqualTo(IrRequest.class);
            }
        }
    }

    @Test
    void openAiChatStreamWriterHonorsIncludeUsageFromContext() {
        OpenAiChatAdapter adapter = new OpenAiChatAdapter();
        ProtocolStreamWriter writer = adapter.streamWriter(new StreamWriteContext("gpt-4o", true));

        writer.write(new IrStreamEvent.ResponseStart("chatcmpl-1", "gpt-4o", 1700000000L));
        writer.write(new IrStreamEvent.UsageEvent(
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM)));
        List<SseEvent> completed = writer.write(
                new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));

        assertThat(completed).hasSize(3);
        assertThat(completed.get(1).data()).contains("\"prompt_tokens\":10");
        assertThat(completed.get(2).data()).isEqualTo("[DONE]");
    }

    @Test
    void openAiChatWriteRequestPreservesSingleAndMultipleTextBlocks() {
        OpenAiChatAdapter adapter = new OpenAiChatAdapter();
        IrRequest request = new IrRequest(
                "gpt-4o",
                List.of(
                        IrMessage.text(IrRole.USER, "single block"),
                        new IrMessage(IrRole.USER, List.of(
                                new IrContentBlock.TextBlock("part-1 "),
                                new IrContentBlock.TextBlock("part-2")))),
                false,
                false,
                128,
                null,
                null,
                List.of());

        JsonNode wire = adapter.writeRequest(request);
        assertThat(wire.get("messages").get(0).get("content").asString()).isEqualTo("single block");
        assertThat(wire.get("messages").get(1).get("content").asString()).isEqualTo("part-1 part-2");
    }
}
