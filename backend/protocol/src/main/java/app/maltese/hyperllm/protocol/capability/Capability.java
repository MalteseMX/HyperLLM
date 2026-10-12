package app.maltese.hyperllm.protocol.capability;

/**
 * Features that may differ across protocols and upstream models.
 */
public enum Capability {
    TEXT,
    IMAGE,
    FILE,
    TOOL_CALL,
    TOOL_RESULT,
    THINKING,
    REFUSAL,
    STREAMING,
    USAGE,
    PARALLEL_TOOL_CALLS,
    TOOL_CHOICE_REQUIRED,
    DEVELOPER_ROLE,
    STATE_PREVIOUS_RESPONSE_ID,
    STATE_STORE,
    STATE_BACKGROUND,
    HOSTED_WEB_SEARCH,
    HOSTED_FILE_SEARCH,
    HOSTED_COMPUTER_USE,
    HOSTED_CODE_INTERPRETER
}
