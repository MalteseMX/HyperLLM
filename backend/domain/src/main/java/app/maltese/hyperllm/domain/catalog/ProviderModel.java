package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;

import java.time.Instant;
import java.util.UUID;

public record ProviderModel(
        UUID id,
        UUID providerId,
        String upstreamModel,
        UpstreamProtocol protocol,
        ModelCapabilities capabilities,
        CatalogStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public ProviderModel {
        id = DomainPreconditions.requireNonNull(id, "id");
        providerId = DomainPreconditions.requireNonNull(providerId, "providerId");
        upstreamModel = DomainPreconditions.requireNonBlank(upstreamModel, "upstreamModel");
        protocol = DomainPreconditions.requireNonNull(protocol, "protocol");
        capabilities = DomainPreconditions.requireNonNull(capabilities, "capabilities");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
