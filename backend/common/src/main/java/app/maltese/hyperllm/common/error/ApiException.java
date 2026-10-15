package app.maltese.hyperllm.common.error;

import java.util.List;

/**
 * Expected control-plane failure carrying a canonical error code.
 */
public class ApiException extends RuntimeException {

    private final ErrorCode errorCode;
    private final List<FieldError> errors;

    public ApiException(ErrorCode errorCode, String message) {
        this(errorCode, message, List.of(), null);
    }

    public ApiException(ErrorCode errorCode, String message, List<FieldError> errors) {
        this(errorCode, message, errors, null);
    }

    public ApiException(ErrorCode errorCode, String message, Throwable cause) {
        this(errorCode, message, List.of(), cause);
    }

    public ApiException(
            ErrorCode errorCode,
            String message,
            List<FieldError> errors,
            Throwable cause
    ) {
        super(normalizeMessage(errorCode, message), cause);
        this.errorCode = errorCode;
        this.errors = errors == null ? List.of() : List.copyOf(errors);
    }

    public ErrorCode errorCode() {
        return errorCode;
    }

    public List<FieldError> errors() {
        return errors;
    }

    private static String normalizeMessage(ErrorCode errorCode, String message) {
        if (errorCode == null) {
            throw new IllegalArgumentException("errorCode must not be null");
        }
        return message == null || message.isBlank() ? errorCode.title() : message.trim();
    }
}
