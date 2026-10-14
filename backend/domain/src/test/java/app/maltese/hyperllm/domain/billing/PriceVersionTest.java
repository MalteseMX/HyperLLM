package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.Money;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThatThrownBy;

class PriceVersionTest {

    private static final Instant NOW = Instant.parse("2026-01-01T00:00:00Z");

    @Test
    void downstreamPriceCannotSetProviderTarget() {
        assertThatThrownBy(() -> new NewPriceVersion(
                PriceScope.DOWNSTREAM,
                UUID.randomUUID(),
                UUID.randomUUID(),
                CurrencyCode.of("USD"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                NOW))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void providerPriceRequiresProviderTarget() {
        assertThatThrownBy(() -> new NewPriceVersion(
                PriceScope.PROVIDER,
                null,
                null,
                CurrencyCode.of("USD"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                NOW))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rateCurrencyMustMatchPriceCurrency() {
        assertThatThrownBy(() -> new NewPriceVersion(
                PriceScope.DOWNSTREAM,
                UUID.randomUUID(),
                null,
                CurrencyCode.of("USD"),
                Money.of("1", "EUR"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                Money.of("1", "USD"),
                NOW))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
