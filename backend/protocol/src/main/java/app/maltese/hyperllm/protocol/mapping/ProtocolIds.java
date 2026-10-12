package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.capability.Protocol;

import java.util.UUID;

/**
 * Generates wire-appropriate response identifiers for cross-protocol output.
 */
public final class ProtocolIds {

    private ProtocolIds() {
    }

    public static String generate(Protocol protocol) {
        String suffix = UUID.randomUUID().toString().replace("-", "");
        return switch (protocol) {
            case OPENAI_CHAT -> "chatcmpl-" + suffix;
            case OPENAI_RESPONSES -> "resp_" + suffix;
            case ANTHROPIC_MESSAGES -> "msg_" + suffix;
        };
    }
}
