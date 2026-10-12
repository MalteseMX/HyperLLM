package app.maltese.hyperllm.protocol.ir;

/**
 * Canonical IR message roles.
 *
 * <p>Adapters must map protocol roles explicitly. A role that cannot be
 * represented by the target protocol must be rejected instead of silently
 * coerced.</p>
 */
public enum IrRole {
    SYSTEM,
    DEVELOPER,
    USER,
    ASSISTANT,
    TOOL
}
