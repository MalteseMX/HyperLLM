package app.maltese.hyperllm.protocol.ir;

/**
 * Canonical error categories.
 */
public enum IrErrorType {
    INVALID_REQUEST,
    AUTHENTICATION,
    PERMISSION,
    NOT_FOUND,
    RATE_LIMIT,
    TIMEOUT,
    UPSTREAM_ERROR,
    OVERLOADED,
    CANCELLED,
    INTERNAL
}
