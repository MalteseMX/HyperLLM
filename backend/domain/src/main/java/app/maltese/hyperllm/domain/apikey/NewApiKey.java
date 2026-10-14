package app.maltese.hyperllm.domain.apikey;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

public record NewApiKey(
        UUID workspaceId,
        UUID projectId,
        String name,
        String keyPrefix,
        String keyHash,
        Instant expiresAt
) {

    public NewApiKey {
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        projectId = DomainPreconditions.requireNonNull(projectId, "projectId");
        name = DomainPreconditions.requireNonBlank(name, "name");
        keyPrefix = DomainPreconditions.requireNonBlank(keyPrefix, "keyPrefix");
        keyHash = DomainPreconditions.requireNonBlank(keyHash, "keyHash");
    }
}
