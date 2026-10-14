package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Money;

import java.time.Instant;
import java.util.UUID;

public record NewPriceVersion(
        PriceScope scope,
        UUID downstreamModelId,
        UUID providerModelId,
        CurrencyCode currency,
        Money inputPerMillion,
        Money outputPerMillion,
        Money cacheReadPerMillion,
        Money cacheWritePerMillion,
        Instant effectiveAt
) {

    public NewPriceVersion {
        scope = DomainPreconditions.requireNonNull(scope, "scope");
        PriceVersion.validateTarget(scope, downstreamModelId, providerModelId);
        currency = DomainPreconditions.requireNonNull(currency, "currency");
        inputPerMillion = requireRate(inputPerMillion, currency, "inputPerMillion");
        outputPerMillion = requireRate(outputPerMillion, currency, "outputPerMillion");
        cacheReadPerMillion = requireRate(cacheReadPerMillion, currency, "cacheReadPerMillion");
        cacheWritePerMillion = requireRate(cacheWritePerMillion, currency, "cacheWritePerMillion");
        effectiveAt = DomainPreconditions.requireNonNull(effectiveAt, "effectiveAt");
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
