package app.maltese.hyperllm.protocol.ir;

import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class IrRequestTest {

    @Test
    void copiesMessagesAndStopSequences() {
        List<IrMessage> messages = new ArrayList<>();
        messages.add(IrMessage.text(IrRole.USER, "hello"));
        List<String> stop = new ArrayList<>(List.of("END"));

        IrRequest request = new IrRequest("gpt-test", messages, false, false,
                128, 0.2, 0.9, stop);

        messages.clear();
        stop.add("OTHER");

        assertThat(request.messages()).hasSize(1);
        assertThat(request.stop()).containsExactly("END");
    }

    @Test
    void rejectsInvalidGenerationParameters() {
        assertThatThrownBy(() -> new IrRequest("gpt-test", List.of(), false, false,
                0, null, null, List.of()))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("maxTokens");

        assertThatThrownBy(() -> new IrRequest("gpt-test", List.of(), false, false,
                null, -0.1, null, List.of()))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("temperature");

        assertThatThrownBy(() -> new IrRequest("gpt-test", List.of(), false, false,
                null, null, 1.1, List.of()))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("topP");
    }

    @Test
    void rejectsBlankModel() {
        assertThatThrownBy(() -> new IrRequest(" ", List.of(), false, false,
                null, null, null, List.of()))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("model");
    }

    @Test
    void usageTotalsInputAndOutputTokens() {
        IrUsage usage = new IrUsage(10, 5, 2, 1, 3, UsageSource.UPSTREAM);

        assertThat(usage.totalTokens()).isEqualTo(15);
    }
}
