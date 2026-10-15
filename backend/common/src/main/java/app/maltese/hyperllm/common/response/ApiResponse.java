package app.maltese.hyperllm.common.response;

import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.common.error.FieldError;

import java.util.List;

/**
 * Unified control-plane response body.
 *
 * <p>HTTP status still carries the failure category; {@code code} is the
 * stable machine-readable code. Success uses {@link #OK_CODE}.
 */
public record ApiResponse<T>(
        String code,
        String message,
        T data,
        List<FieldError> errors,
        String requestId
) {

    public static final String OK_CODE = "ok";
    public static final String OK_MESSAGE = "success";

    public ApiResponse {
        code = requireText(code, "code");
        message = requireText(message, "message");
        requestId = requireText(requestId, "requestId");
        errors = errors == null ? List.of() : List.copyOf(errors);
    }

    public static <T> ApiResponse<T> ok(T data, String requestId) {
        return new ApiResponse<>(OK_CODE, OK_MESSAGE, data, List.of(), requestId);
    }

    public static ApiResponse<Void> error(ErrorCode errorCode, String requestId) {
        return error(errorCode, errorCode.title(), List.of(), requestId);
    }

    public static ApiResponse<Void> error(
            ErrorCode errorCode,
            String message,
            List<FieldError> errors,
            String requestId
    ) {
        if (errorCode == null) {
            throw new IllegalArgumentException("errorCode must not be null");
        }
        return new ApiResponse<>(
                errorCode.code(),
                message == null || message.isBlank() ? errorCode.title() : message.trim(),
                null,
                errors,
                requestId);
    }

    public boolean success() {
        return OK_CODE.equals(code);
    }

    private static String requireText(String value, String name) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(name + " must not be blank");
        }
        return value.trim();
    }
}
