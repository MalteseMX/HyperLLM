package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrToolChoice;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

class ProtocolMatrixFixtureTest {

    private static final Map<Protocol, String> REQUEST_FIXTURES = Map.of(
            Protocol.ANTHROPIC_MESSAGES, "request-anthropic.json",
            Protocol.OPENAI_CHAT, "request-chat.json",
            Protocol.OPENAI_RESPONSES, "request-responses.json");

    private static final Map<Protocol, String> RESPONSE_FIXTURES = Map.of(
            Protocol.ANTHROPIC_MESSAGES, "response-anthropic.json",
            Protocol.OPENAI_CHAT, "response-chat.json",
            Protocol.OPENAI_RESPONSES, "response-responses.json");

    private final ProtocolAdapterRegistry registry = ProtocolAdapterRegistry.defaults();
    private final CrossProtocolConverter converter = new CrossProtocolConverter(registry);

    @Test
    void convertsEveryRequestFixtureToEveryProtocol() {
        for (Protocol source : Protocol.values()) {
            JsonNode sourceWire = fixture(REQUEST_FIXTURES.get(source));

            for (Protocol target : Protocol.values()) {
                JsonNode targetWire = converter.convertRequest(sourceWire, source, target);
                IrRequest decoded = registry.get(target).readRequest(targetWire);

                assertThat(decoded.model()).as(source + " -> " + target)
                        .isEqualTo("source-model");
                assertThat(decoded.maxTokens()).as(source + " -> " + target).isEqualTo(128);
                assertThat(decoded.tools()).as(source + " -> " + target).hasSize(1);
                assertThat(decoded.toolChoice()).as(source + " -> " + target)
                        .isInstanceOf(IrToolChoice.Auto.class);
                assertThat(decoded.messagesWithInstructions()).as(source + " -> " + target)
                        .extracting(IrMessage::role)
                        .containsExactly(IrRole.SYSTEM, IrRole.USER,
                                IrRole.ASSISTANT, IrRole.TOOL);
                assertThat(decoded.messagesWithInstructions().get(2).content().get(0).type())
                        .as(source + " -> " + target)
                        .isEqualTo(IrContentType.TOOL_CALL);
                assertThat(decoded.messagesWithInstructions().get(3).content().get(0).type())
                        .as(source + " -> " + target)
                        .isEqualTo(IrContentType.TOOL_RESULT);
            }
        }
    }

    @Test
    void convertsEveryResponseFixtureToEveryProtocol() {
        for (Protocol source : Protocol.values()) {
            JsonNode sourceWire = fixture(RESPONSE_FIXTURES.get(source));

            for (Protocol target : Protocol.values()) {
                JsonNode targetWire = converter.convertResponse(
                        sourceWire, source, target, null, "downstream-alias");
                IrResponse decoded = registry.get(target).readResponse(targetWire);

                assertThat(decoded.model()).as(source + " -> " + target)
                        .isEqualTo("downstream-alias");
                assertThat(decoded.finishReason()).as(source + " -> " + target)
                        .isEqualTo(IrFinishReason.TOOL_CALLS);
                assertThat(decoded.content()).as(source + " -> " + target)
                        .extracting(IrContentBlock::type)
                        .containsExactly(IrContentType.TEXT, IrContentType.TOOL_CALL);
                assertThat(decoded.usage()).as(source + " -> " + target)
                        .isEqualTo(new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM));
                if (source != target) {
                    assertThat(decoded.id()).as(source + " -> " + target)
                            .startsWith(prefix(target));
                }
            }
        }
    }

    private static String prefix(Protocol protocol) {
        return switch (protocol) {
            case OPENAI_CHAT -> "chatcmpl-";
            case OPENAI_RESPONSES -> "resp_";
            case ANTHROPIC_MESSAGES -> "msg_";
        };
    }

    private static JsonNode fixture(String name) {
        String path = "/fixtures/3x3/" + name;
        try (InputStream in = ProtocolMatrixFixtureTest.class.getResourceAsStream(path)) {
            if (in == null) {
                throw new IllegalStateException("missing fixture " + path);
            }
            return JsonSupport.parse(in.readAllBytes());
        } catch (IOException e) {
            throw new IllegalStateException("failed to read fixture " + path, e);
        }
    }
}
