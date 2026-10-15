package app.maltese.hyperllm.common.kafka;

import java.util.UUID;

/**
 * Partition key conventions from ADR 0008.
 */
public final class KafkaPartitionKeys {

    private KafkaPartitionKeys() {
    }

    public static String wallet(UUID walletId) {
        return requireId(walletId, "walletId");
    }

    public static String workspace(UUID workspaceId) {
        return requireId(workspaceId, "workspaceId");
    }

    public static String provider(UUID providerId) {
        return requireId(providerId, "providerId");
    }

    public static String fixed(String value) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException("partition key must not be blank");
        }
        return value.trim();
    }

    private static String requireId(UUID id, String name) {
        if (id == null) {
            throw new IllegalArgumentException(name + " must not be null");
        }
        return id.toString();
    }
}
