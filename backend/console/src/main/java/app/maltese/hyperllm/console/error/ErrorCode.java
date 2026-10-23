package app.maltese.hyperllm.console.error;

/**
 * Canonical API error codes shared by control-plane and data-plane handlers.
 *
 * <p>Wire-specific protocol error codes stay in their protocol adapters.
 */
public enum ErrorCode {

    INVALID_REQUEST(400, "invalid_request", "Invalid request", false),
    VALIDATION_FAILED(400, "validation_failed", "Validation failed", false),
    UNAUTHENTICATED(401, "unauthenticated", "Authentication required", false),
    INSUFFICIENT_BALANCE(402, "insufficient_balance", "Insufficient balance", false),
    FORBIDDEN(403, "forbidden", "Forbidden", false),
    NOT_FOUND(404, "not_found", "Resource not found", false),
    METHOD_NOT_ALLOWED(405, "method_not_allowed", "Method not allowed", false),
    CONFLICT(409, "conflict", "Conflict", false),
    PRECONDITION_FAILED(412, "precondition_failed", "Precondition failed", false),
    PAYLOAD_TOO_LARGE(413, "payload_too_large", "Payload too large", false),
    UNSUPPORTED_MEDIA_TYPE(415, "unsupported_media_type", "Unsupported media type", false),
    UNPROCESSABLE_ENTITY(422, "unprocessable_entity", "Unprocessable entity", false),
    SECOND_FACTOR_REQUIRED(428, "second_factor_required", "Second factor required", false),
    RATE_LIMITED(429, "rate_limited", "Too many requests", true),
    INTERNAL_ERROR(500, "internal_error", "Internal server error", false),
    UPSTREAM_ERROR(502, "upstream_error", "Upstream error", true),
    SERVICE_UNAVAILABLE(503, "service_unavailable", "Service unavailable", true),
    UPSTREAM_TIMEOUT(504, "upstream_timeout", "Upstream timeout", true);

    private final int httpStatus;
    private final String code;
    private final String title;
    private final boolean retryable;

    ErrorCode(int httpStatus, String code, String title, boolean retryable) {
        this.httpStatus = httpStatus;
        this.code = code;
        this.title = title;
        this.retryable = retryable;
    }

    public int httpStatus() {
        return httpStatus;
    }

    public String code() {
        return code;
    }

    public String title() {
        return title;
    }

    public boolean retryable() {
        return retryable;
    }

    public static ErrorCode fromCode(String code) {
        if (code == null) {
            throw new IllegalArgumentException("error code must not be null");
        }
        for (ErrorCode candidate : values()) {
            if (candidate.code.equals(code)) {
                return candidate;
            }
        }
        throw new IllegalArgumentException("unknown control-plane error code: " + code);
    }
}
