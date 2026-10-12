package app.maltese.hyperllm.protocol.ir;

/**
 * Canonical IR content block types.
 */
public enum IrContentType {
    TEXT,
    IMAGE,
    FILE,
    TOOL_CALL,
    TOOL_RESULT,
    THINKING,
    REFUSAL
}
