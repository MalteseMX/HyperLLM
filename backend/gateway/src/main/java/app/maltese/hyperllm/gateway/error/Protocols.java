package app.maltese.hyperllm.gateway.error;

import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.protocol.capability.Protocol;

public final class Protocols {

    private Protocols() {
    }

    public static Protocol fromUpstream(UpstreamProtocol protocol) {
        return switch (protocol) {
            case OPENAI_CHAT -> Protocol.OPENAI_CHAT;
            case OPENAI_RESPONSES -> Protocol.OPENAI_RESPONSES;
            case ANTHROPIC_MESSAGES -> Protocol.ANTHROPIC_MESSAGES;
        };
    }

    public static Protocol fromPath(String path) {
        if (path == null) {
            return Protocol.OPENAI_CHAT;
        }
        if (path.endsWith("/v1/messages")) {
            return Protocol.ANTHROPIC_MESSAGES;
        }
        if (path.endsWith("/v1/responses")) {
            return Protocol.OPENAI_RESPONSES;
        }
        return Protocol.OPENAI_CHAT;
    }

    public static String path(Protocol protocol) {
        return switch (protocol) {
            case OPENAI_CHAT -> "/v1/chat/completions";
            case OPENAI_RESPONSES -> "/v1/responses";
            case ANTHROPIC_MESSAGES -> "/v1/messages";
        };
    }
}
