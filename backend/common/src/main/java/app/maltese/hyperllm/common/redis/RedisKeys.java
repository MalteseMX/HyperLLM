package app.maltese.hyperllm.common.redis;

import java.util.UUID;

/**
 * Redis key naming shared by gateway and worker.
 *
 * <p>Keys follow {@code hyperllm:{env}:...}. TTL and value semantics belong
 * to the owning feature; this type only builds names.
 */
public final class RedisKeys {

    private final String prefix;

    private RedisKeys(String environment) {
        this.prefix = "hyperllm:" + segment(environment, "environment") + ":";
    }

    public static RedisKeys of(String environment) {
        return new RedisKeys(environment);
    }

    public String prefix() {
        return prefix;
    }

    public String authKey(String keyHash) {
        return prefix + "auth:key:" + segment(keyHash, "keyHash");
    }

    public String rateKey(String scope, String id, String window) {
        return prefix + "rate:"
                + segment(scope, "scope") + ":"
                + segment(id, "id") + ":"
                + segment(window, "window");
    }

    public String walletAvailable(UUID workspaceId) {
        return prefix + "wallet:" + requireId(workspaceId, "workspaceId") + ":available";
    }

    public String walletAdjustment(UUID adjustmentId) {
        return prefix + "wallet:adj:" + requireId(adjustmentId, "adjustmentId");
    }

    public String hold(UUID requestId) {
        return prefix + "hold:" + requireId(requestId, "requestId");
    }

    public String configCurrent() {
        return prefix + "config:snapshot:current";
    }

    public String configSnapshot(String version) {
        return prefix + "config:snapshot:" + segment(version, "version");
    }

    private static String segment(String value, String name) {
        if (value == null) {
            throw new IllegalArgumentException(name + " must not be null");
        }
        String trimmed = value.trim();
        if (trimmed.isEmpty()) {
            throw new IllegalArgumentException(name + " must not be blank");
        }
        if (trimmed.indexOf(':') >= 0 || trimmed.chars().anyMatch(Character::isWhitespace)) {
            throw new IllegalArgumentException(name + " must not contain ':' or whitespace");
        }
        return trimmed;
    }

    private static String requireId(UUID id, String name) {
        if (id == null) {
            throw new IllegalArgumentException(name + " must not be null");
        }
        return id.toString();
    }
}
