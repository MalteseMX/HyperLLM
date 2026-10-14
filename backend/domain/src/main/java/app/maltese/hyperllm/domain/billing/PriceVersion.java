package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Money;

import java.time.Instant;
import java.util.UUID;

/**
 * Immutable price version. Exactly one target ID is set, matching the
 * database check constraint.
 */
public record PriceVersion(
        UUID id,
        PriceScope scope,
        UUID downstreamModelId,
        UUID providerModelId,
        CurrencyCode currency,
        Money inputPerMillion,
        Money outputPerMillion,
        Money cacheReadPerMillion,
        Money cacheWritePerMillion,
        Instant effectiveAt,
        Instant createdAt
) {

    public PriceVersion {
        id = DomainPreconditions.requireNonNull(id, "id");
        scope = DomainPreconditions.requireNonNull(scope, "scope");
        validateTarget(scope, downstreamModelId, providerModelId);
        currency = DomainPreconditions.requireNonNull(currency, "currency");
        inputPerMillion = requireRate(inputPerMillion, currency, "inputPerMillion");
        outputPerMillion = requireRate(outputPerMillion, currency, "outputPerMillion");
        cacheReadPerMillion = requireRate(cacheReadPerMillion, currency, "cacheReadPerMillion");
        cacheWritePerMillion = requireRate(cacheWritePerMillion, currency, "cacheWritePerMillion");
        effectiveAt = DomainPreconditions.requireNonNull(effectiveAt, "effectiveAt");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
    }

    static void validateTarget(PriceScope scope, UUID downstreamModelId, UUID providerModelId) {
        if (scope == PriceScope.DOWNSTREAM) {
            if (downstreamModelId == null || providerModelId != null) {
                throw new IllegalArgumentException(
                        "downstream price must set only downstreamModelId");
            }
        } else if (providerModelId == null || downstreamModelId != null) {
            throw new IllegalArgumentException(
                    "provider price must set only providerModelId");
        }
    }

    private static Money requireRate(Money rate, CurrencyCode currency, String name) {
        DomainPreconditions.requireNonNull(rate, name);
        if (!rate.currency().equals(currency)) {
            throw new IllegalArgumentException(name + " currency must match price currency");
        }
        if (rate.isNegative()) {
            throw new IllegalArgumentException(name + " must not be negative");
        }
        return rate;
    }
}
