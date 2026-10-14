package app.maltese.hyperllm.domain.shared;

import org.junit.jupiter.api.Test;

import java.math.BigDecimal;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class MoneyTest {

    private static final CurrencyCode USD = CurrencyCode.of("usd");

    @Test
    void normalizesToEightDecimalPlaces() {
        Money money = Money.of("1.234567895", "USD");

        assertThat(money.amount()).isEqualByComparingTo("1.23456790");
        assertThat(money.amount().scale()).isEqualTo(8);
    }

    @Test
    void allowsNegativeAmountsForBalances() {
        Money money = Money.of("-0.02", "USD");

        assertThat(money.isNegative()).isTrue();
    }

    @Test
    void rejectsNegativeNonNegativeMoney() {
        assertThatThrownBy(() -> Money.nonNegative(new BigDecimal("-0.01"), USD))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsCurrencyMismatch() {
        Money usd = Money.of("1", "USD");
        Money eur = Money.of("1", "EUR");

        assertThatThrownBy(() -> usd.plus(eur))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsAmountsBeyondNumericPrecision() {
        assertThatThrownBy(() -> Money.of("123456789012345678901", "USD"))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void normalizesCurrencyCode() {
        assertThat(CurrencyCode.of(" usd ").code()).isEqualTo("USD");
    }
}
