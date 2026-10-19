package app.maltese.hyperllm.gateway.routing;

import app.maltese.hyperllm.protocol.capability.Capability;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrState;
import app.maltese.hyperllm.protocol.ir.IrTool;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

class RequestFeaturesTest {

    @Test
    void extractsContentAndStateFeatures() {
        IrRequest request = new IrRequest(
                "model",
                List.of(new IrMessage(IrRole.USER, List.of(
                        new IrContentBlock.ImageBlock(
                                new app.maltese.hyperllm.protocol.ir.IrMediaSource.Url(
                                        "image/png", "https://example.com/image.png"),
                                null),
                        new IrContentBlock.ThinkingBlock("think", null)))),
                true,
                true,
                128,
                null,
                null,
                List.of(),
                List.of(new IrTool("lookup", null, JsonSupport.objectNode(), null)),
                app.maltese.hyperllm.protocol.ir.IrToolChoice.required(),
                true,
                new IrState("resp_1", true, false));

        RequestFeatures features = RequestFeatures.from(request);

        assertThat(features.required()).contains(
                Capability.TEXT,
                Capability.IMAGE,
                Capability.THINKING,
                Capability.TOOL_CALL,
                Capability.STREAMING,
                Capability.USAGE,
                Capability.PARALLEL_TOOL_CALLS,
                Capability.TOOL_CHOICE_REQUIRED,
                Capability.STATE_PREVIOUS_RESPONSE_ID,
                Capability.STATE_STORE,
                Capability.STATE_BACKGROUND);
    }
}
