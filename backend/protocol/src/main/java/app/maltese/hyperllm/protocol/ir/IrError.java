package app.maltese.hyperllm.protocol.ir;

/**
 * A canonical error.
 *
 * @param code           optional protocol or provider specific code
 * @param upstreamStatus optional upstream HTTP status
 */
public record IrError(
        IrErrorType type,
        String code,
        String message,
        boolean retryable,
        Integer upstreamStatus
) {

    public IrError {
        if (type == null) {
            throw new IllegalArgumentException("type must not be null");
        }
        if (message == null || message.isBlank()) {
            throw new IllegalArgumentException("message must not be blank");
        }
        if (upstreamStatus != null && (upstreamStatus < 100 || upstreamStatus > 599)) {
            throw new IllegalArgumentException("upstreamStatus must be a valid HTTP status");
        }
    }

    public static IrError invalidRequest(String message) {
        return new IrError(IrErrorType.INVALID_REQUEST, null, message, false, null);
    }
}
