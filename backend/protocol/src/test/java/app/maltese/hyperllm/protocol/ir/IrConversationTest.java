package app.maltese.hyperllm.protocol.ir;

import org.junit.jupiter.api.Test;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class IrConversationTest {

    @Test
    void preservesMixedUserMessageAndBoundaries() {
        IrMessage mixed = new IrMessage(IrRole.USER, List.of(
                result("call_2"), result("call_1"), new IrContentBlock.TextBlock("continue")));
        IrMessage next = IrMessage.text(IrRole.USER, "another message");

        assertThat(IrConversation.groupToolTurns(List.of(mixed, next)))
                .containsExactly(mixed, next);
        assertThat(mixed.content()).extracting(IrContentBlock::type).containsExactly(
                IrContentType.TOOL_RESULT, IrContentType.TOOL_RESULT, IrContentType.TEXT);
    }

    @Test
    void groupsFragmentsInOrderWithoutCrossingAssistantBoundary() {
        IrMessage assistant = IrMessage.text(IrRole.ASSISTANT, "next turn");
        List<IrMessage> grouped = IrConversation.groupToolTurns(List.of(
                new IrMessage(IrRole.TOOL, List.of(result("call_2"))),
                new IrMessage(IrRole.TOOL, List.of(result("call_1"))),
                IrMessage.text(IrRole.USER, "continue"), assistant,
                new IrMessage(IrRole.TOOL, List.of(result("call_3")))));

        assertThat(grouped).hasSize(3);
        assertThat(grouped.get(0).content()).containsExactly(
                result("call_2"), result("call_1"), new IrContentBlock.TextBlock("continue"));
        assertThat(grouped.get(1)).isEqualTo(assistant);
        assertThat(grouped.get(2).content()).containsExactly(result("call_3"));
    }

    @Test
    void projectsMixedReplyIntoResultsAndTrailingUserContent() {
        IrMessage mixed = new IrMessage(IrRole.USER, List.of(
                result("call_2"), result("call_1"), new IrContentBlock.TextBlock("continue")));

        List<IrMessage> split = mixed.splitToolResults();

        assertThat(split).extracting(IrMessage::role)
                .containsExactly(IrRole.TOOL, IrRole.TOOL, IrRole.USER);
        assertThat(split.get(0).content()).containsExactly(result("call_2"));
        assertThat(split.get(1).content()).containsExactly(result("call_1"));
        assertThat(split.get(2).content()).containsExactly(new IrContentBlock.TextBlock("continue"));
        assertThat(mixed.content()).hasSize(3);
        assertThatThrownBy(() -> split.clear()).isInstanceOf(UnsupportedOperationException.class);
    }

    @Test
    void rejectsInvalidResultPlacementInIr() {
        assertThatThrownBy(() -> new IrMessage(IrRole.USER, List.of(
                new IrContentBlock.TextBlock("before"), result("call_1"))))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("must precede");
        assertThatThrownBy(() -> IrMessage.text(IrRole.TOOL, "not a result"))
                .isInstanceOf(IllegalArgumentException.class);
        assertThatThrownBy(() -> new IrMessage(IrRole.TOOL, List.of()))
                .isInstanceOf(IllegalArgumentException.class);
    }

    private static IrContentBlock.ToolResultBlock result(String id) {
        return new IrContentBlock.ToolResultBlock(id,
                List.of(new IrContentBlock.TextBlock(id)), false);
    }
}
