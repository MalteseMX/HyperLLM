package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.util.UUID;

public record NewRoute(
        UUID downstreamModelId,
        UUID providerModelId,
        int priority,
        int weight,
        Integer maxConcurrency
) {

    public NewRoute {
        downstreamModelId = DomainPreconditions.requireNonNull(downstreamModelId, "downstreamModelId");
        providerModelId = DomainPreconditions.requireNonNull(providerModelId, "providerModelId");
        DomainPreconditions.requireNonNegative(weight, "weight");
        if (maxConcurrency != null) {
            DomainPreconditions.requirePositive(maxConcurrency, "maxConcurrency");
        }
    }
}
