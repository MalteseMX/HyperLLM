package app.maltese.hyperllm.domain.apikey;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

/**
 * Project API key. Only the prefix and hash are stored.
 */
public record ApiKey(
        UUID id,
        UUID workspaceId,
        UUID projectId,
        String name,
        String keyPrefix,
        String keyHash,
        ApiKeyStatus status,
        Instant expiresAt,
        Instant lastUsedAt,
        Instant createdAt,
        Instant revokedAt
) {

    public ApiKey {
        id = DomainPreconditions.requireNonNull(id, "id");
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        projectId = DomainPreconditions.requireNonNull(projectId, "projectId");
        name = DomainPreconditions.requireNonBlank(name, "name");
        keyPrefix = DomainPreconditions.requireNonBlank(keyPrefix, "keyPrefix");
        keyHash = DomainPreconditions.requireNonBlank(keyHash, "keyHash");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        if ((status == ApiKeyStatus.REVOKED) != (revokedAt != null)) {
            throw new IllegalArgumentException(
                    "revokedAt must be set if and only if status is revoked");
        }
    }

    public ApiKey revoke(Instant at) {
        return new ApiKey(id, workspaceId, projectId, name, keyPrefix, keyHash,
                ApiKeyStatus.REVOKED, expiresAt, lastUsedAt, createdAt,
                DomainPreconditions.requireNonNull(at, "at"));
    }

    public ApiKey touch(Instant at) {
        return new ApiKey(id, workspaceId, projectId, name, keyPrefix, keyHash,
                status, expiresAt, DomainPreconditions.requireNonNull(at, "at"),
                createdAt, revokedAt);
    }
}
