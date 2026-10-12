package app.maltese.hyperllm.protocol.ir;

/**
 * Canonical finish reasons.
 */
public enum IrFinishReason {
    STOP,
    LENGTH,
    TOOL_CALLS,
    CONTENT_FILTER,
    REFUSAL,
    ERROR,
    UNKNOWN
}
