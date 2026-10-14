package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.Money;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

class PriceResolverTest {

    @Test
    void choosesLatestEffectiveVersionAtRequestTime() {
        UUID target = UUID.randomUUID();
        PriceVersion older = price(target, "2026-01-01T00:00:00Z", "1");
        PriceVersion newer = price(target, "2026-02-01T00:00:00Z", "2");
        PriceVersion future = price(target, "2026-03-01T00:00:00Z", "3");

        Optional<PriceVersion> resolved = PriceResolver.resolve(
                List.of(older, newer, future),
                PriceScope.DOWNSTREAM,
                target,
                Instant.parse("2026-02-15T00:00:00Z"));

        assertThat(resolved).containsSame(newer);
    }

    @Test
    void ignoresOtherScopesAndTargets() {
        UUID target = UUID.randomUUID();
        PriceVersion otherTarget = price(UUID.randomUUID(), "2026-01-01T00:00:00Z", "1");

        Optional<PriceVersion> resolved = PriceResolver.resolve(
                List.of(otherTarget),
                PriceScope.DOWNSTREAM,
                target,
                Instant.parse("2026-02-15T00:00:00Z"));

        assertThat(resolved).isEmpty();
    }

    private static PriceVersion price(UUID target, String effectiveAt, String inputRate) {
        CurrencyCode usd = CurrencyCode.of("USD");
        return new PriceVersion(
                UUID.randomUUID(),
                PriceScope.DOWNSTREAM,
                target,
                null,
                usd,
                Money.of(inputRate, "USD"),
                Money.zero(usd),
                Money.zero(usd),
                Money.zero(usd),
                Instant.parse(effectiveAt),
                Instant.parse("2026-01-01T00:00:00Z"));
    }
}
