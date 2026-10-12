package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrTool;
import app.maltese.hyperllm.protocol.ir.IrToolChoice;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

class CrossProtocolConverterTest {

    private final ProtocolAdapterRegistry registry = ProtocolAdapterRegistry.defaults();
    private final CrossProtocolConverter converter = new CrossProtocolConverter(registry);

    @Test
    void convertsRequestsAcrossAllProtocolPairs() {
        IrRequest request = canonicalRequest();
        for (Protocol source : Protocol.values()) {
            ProtocolAdapter sourceAdapter = registry.get(source);
            JsonNode sourceWire = sourceAdapter.writeRequest(request);

            for (Protocol target : Protocol.values()) {
                JsonNode targetWire = converter.convertRequest(sourceWire, source, target);
                IrRequest decoded = registry.get(target).readRequest(targetWire);

                assertThat(decoded.model()).as(source + " -> " + target).isEqualTo("model-alias");
                assertThat(decoded.maxTokens()).as(source + " -> " + target).isEqualTo(128);
                assertThat(decoded.tools()).as(source + " -> " + target).hasSize(1);
                assertThat(decoded.toolChoice()).as(source + " -> " + target)
                        .isInstanceOf(IrToolChoice.Auto.class);
                assertThat(decoded.messages()).as(source + " -> " + target)
                        .extracting(IrMessage::role)
                        .containsExactly(IrRole.SYSTEM, IrRole.USER,
                                IrRole.ASSISTANT, IrRole.TOOL);
                assertThat(decoded.messages().get(2).content().get(0).type())
                        .as(source + " -> " + target)
                        .isEqualTo(IrContentType.TOOL_CALL);
                assertThat(decoded.messages().get(3).content().get(0).type())
                        .as(source + " -> " + target)
                        .isEqualTo(IrContentType.TOOL_RESULT);
            }
        }
    }

    @Test
    void convertsResponsesAcrossAllProtocolPairs() {
        IrResponse response = new IrResponse(
                "resp-1", "model-alias", 1,
                List.of(
                        new IrContentBlock.TextBlock("hello"),
                        new IrContentBlock.ToolCallBlock(
                                "call_1", "lookup", JsonSupport.parse("{\"q\":\"x\"}"))),
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM),
                IrFinishReason.TOOL_CALLS);

        for (Protocol source : Protocol.values()) {
            JsonNode sourceWire = registry.get(source).writeResponse(response);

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
            }
        }
    }

    @Test
    void estimatesUsageWhenUpstreamOmitsIt() {
        IrResponse response = new IrResponse(
                "resp-1", "model-alias", 1,
                List.of(new IrContentBlock.TextBlock("a".repeat(40))),
                IrUsage.empty(UsageSource.ESTIMATED),
                IrFinishReason.STOP);

        IrUsage estimated = UsageNormalizer.ensureUsage(
                response.usage(), canonicalRequest(), response);

        assertThat(estimated.source()).isEqualTo(UsageSource.ESTIMATED);
        assertThat(estimated.inputTokens()).isGreaterThan(0);
        assertThat(estimated.outputTokens()).isGreaterThan(0);
    }

    @Test
    void normalizesModelAndPreservesUpstreamUsage() {
        IrResponse response = new IrResponse(
                "resp-1", "upstream-model", 1,
                List.of(new IrContentBlock.TextBlock("hello")),
                new IrUsage(10, 5, 0, 0, 0, UsageSource.UPSTREAM),
                IrFinishReason.STOP);

        IrResponse normalized = ResponseNormalizer.normalize(
                response, canonicalRequest(), "downstream-alias");

        assertThat(normalized.model()).isEqualTo("downstream-alias");
        assertThat(normalized.usage()).isEqualTo(response.usage());
    }

    private static IrRequest canonicalRequest() {
        return new IrRequest(
                "model-alias",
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
                false,
                false,
                128,
                0.2,
                0.9,
                List.of(),
                List.of(new IrTool(
                        "lookup", "look up", JsonSupport.parse("{\"type\":\"object\"}"), null)),
                IrToolChoice.auto(),
                null);
    }
}
