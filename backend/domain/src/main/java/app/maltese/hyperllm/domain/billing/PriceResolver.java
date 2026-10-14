package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.Collection;
import java.util.Comparator;
import java.util.Optional;
import java.util.UUID;

/**
 * Resolves the latest price version that is effective at a point in time.
 */
public final class PriceResolver {

    private PriceResolver() {
    }

    public static Optional<PriceVersion> resolve(
            Collection<PriceVersion> versions,
            PriceScope scope,
            UUID targetId,
            Instant at
    ) {
        DomainPreconditions.requireNonNull(versions, "versions");
        DomainPreconditions.requireNonNull(scope, "scope");
        DomainPreconditions.requireNonNull(targetId, "targetId");
        DomainPreconditions.requireNonNull(at, "at");

        Comparator<PriceVersion> newestFirst = Comparator
                .comparing(PriceVersion::effectiveAt)
                .thenComparing(PriceVersion::createdAt)
                .thenComparing(PriceVersion::id);

        return versions.stream()
                .filter(version -> version.scope() == scope)
                .filter(version -> scope == PriceScope.DOWNSTREAM
                        ? targetId.equals(version.downstreamModelId())
                        : targetId.equals(version.providerModelId()))
                .filter(version -> !version.effectiveAt().isAfter(at))
                .max(newestFirst);
    }
}
