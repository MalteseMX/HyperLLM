package app.maltese.hyperllm.console.apikey;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.UUID;

public final class ApiKeyDtos {

    private ApiKeyDtos() {
    }

    public record ApiKeyResponse(
            UUID id,
            UUID workspaceId,
            UUID projectId,
            String name,
            String keyPrefix,
            String status,
            Instant expiresAt,
            Instant lastUsedAt,
            Instant createdAt,
            Instant revokedAt
    ) {
    }

    public record CreatedApiKeyResponse(
            ApiKeyResponse key,
            String plaintext
    ) {
    }

    public record CreateApiKeyRequest(
            @NotBlank @Size(max = 120) String name,
            Instant expiresAt
    ) {
    }
}
