package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;

import java.time.Instant;
import java.util.UUID;

public record DownstreamModel(
        UUID id,
        UUID modelGroupId,
        String name,
        String displayName,
        ModelCapabilities capabilities,
        CatalogStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public DownstreamModel {
        id = DomainPreconditions.requireNonNull(id, "id");
        modelGroupId = DomainPreconditions.requireNonNull(modelGroupId, "modelGroupId");
        name = DomainPreconditions.requireNonBlank(name, "name");
        displayName = DomainPreconditions.optionalNonBlank(displayName, "displayName");
        capabilities = DomainPreconditions.requireNonNull(capabilities, "capabilities");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
