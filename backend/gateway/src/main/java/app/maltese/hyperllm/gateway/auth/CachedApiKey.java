package app.maltese.hyperllm.gateway.auth;

import java.time.Instant;
import java.util.UUID;

public record CachedApiKey(
        UUID apiKeyId,
        UUID workspaceId,
        UUID projectId,
        UUID walletId,
        String currency,
        String status,
        Instant expiresAt,
        boolean zdrEnabled
) {
}
