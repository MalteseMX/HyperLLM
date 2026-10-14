package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

public record Project(
        UUID id,
        UUID workspaceId,
        String name,
        String slug,
        ProjectStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public Project {
        id = DomainPreconditions.requireNonNull(id, "id");
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        name = DomainPreconditions.requireNonBlank(name, "name");
        slug = DomainPreconditions.requireNonBlank(slug, "slug");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
