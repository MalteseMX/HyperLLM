package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

public record Workspace(
        UUID id,
        String name,
        String slug,
        WorkspaceStatus status,
        boolean zdrEnabled,
        Instant createdAt,
        Instant updatedAt
) {

    public Workspace {
        id = DomainPreconditions.requireNonNull(id, "id");
        name = DomainPreconditions.requireNonBlank(name, "name");
        slug = DomainPreconditions.requireNonBlank(slug, "slug");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
