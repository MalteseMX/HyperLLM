package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

public record ModelGroup(
        UUID id,
        String name,
        String description,
        RoutingStrategy routingStrategy,
        CatalogStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public ModelGroup {
        id = DomainPreconditions.requireNonNull(id, "id");
        name = DomainPreconditions.requireNonBlank(name, "name");
        description = DomainPreconditions.optionalNonBlank(description, "description");
        routingStrategy = DomainPreconditions.requireNonNull(routingStrategy, "routingStrategy");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
