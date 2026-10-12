package app.maltese.hyperllm.protocol.error;

import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;

/**
 * A protocol conversion or validation failure carrying a canonical error.
 */
public class ProtocolException extends RuntimeException {

    private final IrError error;

    public ProtocolException(IrError error) {
        super(error.message());
        this.error = error;
    }

    public ProtocolException(IrError error, Throwable cause) {
        super(error.message(), cause);
        this.error = error;
    }

    public IrError error() {
        return error;
    }

    public static ProtocolException invalidRequest(String message) {
        return new ProtocolException(IrError.invalidRequest(message));
    }

    public static ProtocolException invalidRequest(String message, Throwable cause) {
        return new ProtocolException(IrError.invalidRequest(message), cause);
    }

    public static ProtocolException internal(String message, Throwable cause) {
        return new ProtocolException(
                new IrError(IrErrorType.INTERNAL, null, message, false, null),
                cause);
    }
}
