package app.maltese.hyperllm.protocol.ir;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class IrStreamEventValidatorTest {

    private final IrStreamEventValidator validator = new IrStreamEventValidator();

    @Test
    void requiresExactlyOneTerminalEvent() {
        validator.accept(new IrStreamEvent.ResponseStart("resp-1", "model", 1));
        validator.accept(new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));

        assertThat(validator.terminal()).isTrue();
        validator.requireTerminal();

        assertThatThrownBy(() -> validator.accept(
                new IrStreamEvent.ContentBlockDelta(0, IrContentType.TEXT, "late")))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("after terminal");
    }

    @Test
    void rejectsStreamWithoutTerminalEvent() {
        validator.accept(new IrStreamEvent.ResponseStart("resp-1", "model", 1));

        assertThatThrownBy(validator::requireTerminal)
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("without a terminal");
    }

    @Test
    void rejectsDuplicateUsage() {
        IrUsage usage = IrUsage.empty(UsageSource.UPSTREAM);
        validator.accept(new IrStreamEvent.UsageEvent(usage));

        assertThatThrownBy(() -> validator.accept(new IrStreamEvent.UsageEvent(usage)))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("usage more than once");
    }
}
