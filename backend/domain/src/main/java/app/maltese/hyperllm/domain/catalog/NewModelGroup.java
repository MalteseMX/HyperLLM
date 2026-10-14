package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

public record NewModelGroup(
        String name,
        String description,
        RoutingStrategy routingStrategy
) {

    public NewModelGroup {
        name = DomainPreconditions.requireNonBlank(name, "name");
        description = DomainPreconditions.optionalNonBlank(description, "description");
        routingStrategy = routingStrategy == null ? RoutingStrategy.PRIORITY_WEIGHTED : routingStrategy;
    }
}
