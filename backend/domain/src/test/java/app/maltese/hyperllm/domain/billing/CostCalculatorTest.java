package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

class CostCalculatorTest {

    @Test
    void sumsInputOutputAndCacheBuckets() {
        PriceVersion price = price(
                "3", "15", "0.3", "3.75");
        TokenUsage usage = new TokenUsage(1_000_000, 500_000, 200_000, 100_000);

        Money cost = CostCalculator.calculate(price, usage);

        assertThat(cost.amount()).isEqualByComparingTo("10.93500000");
        assertThat(cost.currency()).isEqualTo(CurrencyCode.of("USD"));
    }

    @Test
    void roundsOnceAtTheEndWithHalfUp() {
        PriceVersion price = price("1", "0", "0", "0");
        TokenUsage usage = new TokenUsage(1, 0, 0, 0);

        Money cost = CostCalculator.calculate(price, usage);

        assertThat(cost.amount()).isEqualByComparingTo("0.00000100");
    }

    private static PriceVersion price(
            String input, String output, String cacheRead, String cacheWrite) {
        CurrencyCode usd = CurrencyCode.of("USD");
        return new PriceVersion(
                UUID.randomUUID(),
                PriceScope.DOWNSTREAM,
                UUID.randomUUID(),
                null,
                usd,
                Money.of(input, "USD"),
                Money.of(output, "USD"),
                Money.of(cacheRead, "USD"),
                Money.of(cacheWrite, "USD"),
                Instant.parse("2026-01-01T00:00:00Z"),
                Instant.parse("2026-01-01T00:00:00Z"));
    }
}
