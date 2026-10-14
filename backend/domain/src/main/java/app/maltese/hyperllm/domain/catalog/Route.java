package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

public record Route(
        UUID id,
        UUID downstreamModelId,
        UUID providerModelId,
        int priority,
        int weight,
        Integer maxConcurrency,
        CatalogStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public Route {
        id = DomainPreconditions.requireNonNull(id, "id");
        downstreamModelId = DomainPreconditions.requireNonNull(downstreamModelId, "downstreamModelId");
        providerModelId = DomainPreconditions.requireNonNull(providerModelId, "providerModelId");
        DomainPreconditions.requireNonNegative(weight, "weight");
        if (maxConcurrency != null) {
            DomainPreconditions.requirePositive(maxConcurrency, "maxConcurrency");
        }
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
