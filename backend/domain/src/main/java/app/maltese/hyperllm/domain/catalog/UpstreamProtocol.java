package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.WireEnum;

/**
 * Upstream wire protocol, matching the provider_model.protocol database check.
 *
 * <p>The protocol module has its own enum for parsing; the gateway maps
 * between the two at the adapter boundary.
 */
public enum UpstreamProtocol implements WireEnum {
    OPENAI_CHAT("openai_chat"),
    OPENAI_RESPONSES("openai_responses"),
    ANTHROPIC_MESSAGES("anthropic_messages");

    private final String wireValue;

    UpstreamProtocol(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
