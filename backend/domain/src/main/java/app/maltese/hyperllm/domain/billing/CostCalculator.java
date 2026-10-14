package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;

import java.math.BigDecimal;
import java.math.RoundingMode;

/**
 * Computes an amount from a price version and normalized token usage.
 *
 * <p>All components are summed in unrounded form and rounded once to the
 * configured scale with HALF_UP.
 */
public final class CostCalculator {

    private static final BigDecimal ONE_MILLION = BigDecimal.valueOf(1_000_000L);

    private CostCalculator() {
    }

    public static Money calculate(PriceVersion price, TokenUsage usage) {
        DomainPreconditions.requireNonNull(price, "price");
        DomainPreconditions.requireNonNull(usage, "usage");

        BigDecimal total = component(price.inputPerMillion(), usage.inputTokens())
                .add(component(price.outputPerMillion(), usage.outputTokens()))
                .add(component(price.cacheReadPerMillion(), usage.cacheReadTokens()))
                .add(component(price.cacheWritePerMillion(), usage.cacheWriteTokens()));

        BigDecimal amount = total.divide(ONE_MILLION, Money.SCALE, RoundingMode.HALF_UP);
        return Money.of(amount, price.currency());
    }

    private static BigDecimal component(Money rate, long tokens) {
        return rate.amount().multiply(BigDecimal.valueOf(tokens));
    }
}
