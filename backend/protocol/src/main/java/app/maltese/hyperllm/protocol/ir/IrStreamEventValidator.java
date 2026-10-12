package app.maltese.hyperllm.protocol.ir;

import app.maltese.hyperllm.protocol.error.ProtocolException;

/**
 * Enforces the IR streaming contract for a single stream.
 */
public final class IrStreamEventValidator {

    private boolean terminal;
    private boolean usageSeen;

    public void accept(IrStreamEvent event) {
        if (event == null) {
            throw new IllegalArgumentException("event must not be null");
        }
        if (terminal) {
            throw ProtocolException.invalidRequest("stream emitted an event after terminal event");
        }
        if (event instanceof IrStreamEvent.UsageEvent) {
            if (usageSeen) {
                throw ProtocolException.invalidRequest("stream emitted usage more than once");
            }
            usageSeen = true;
        }
        if (event instanceof IrStreamEvent.ResponseCompleted
                || event instanceof IrStreamEvent.ErrorEvent) {
            terminal = true;
        }
    }

    public boolean terminal() {
        return terminal;
    }

    public void requireTerminal() {
        if (!terminal) {
            throw ProtocolException.invalidRequest("stream ended without a terminal event");
        }
    }
}
