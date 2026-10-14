package app.maltese.hyperllm.domain.shared;

import java.math.BigDecimal;
import java.math.RoundingMode;

/**
 * Currency amount with a fixed scale of eight, matching numeric(20,8).
 *
 * <p>Negative amounts are allowed, because wallet balances may become
 * negative after settlement. Use {@link #nonNegative(BigDecimal, CurrencyCode)}
 * for prices and ledger amounts.
 */
public record Money(BigDecimal amount, CurrencyCode currency)
        implements Comparable<Money> {

    public static final int SCALE = 8;
    public static final int MAX_PRECISION = 20;

    public Money {
        amount = normalizeAmount(amount);
        currency = DomainPreconditions.requireNonNull(currency, "currency");
    }

    public static Money of(BigDecimal amount, CurrencyCode currency) {
        return new Money(amount, currency);
    }

    public static Money of(String amount, String currency) {
        return new Money(new BigDecimal(amount), CurrencyCode.of(currency));
    }

    public static Money zero(CurrencyCode currency) {
        return new Money(BigDecimal.ZERO, currency);
    }

    public static Money nonNegative(BigDecimal amount, CurrencyCode currency) {
        BigDecimal normalized = normalizeAmount(amount);
        DomainPreconditions.requireNonNegative(normalized, "amount");
        return new Money(normalized, currency);
    }

    public static BigDecimal normalizeAmount(BigDecimal amount) {
        DomainPreconditions.requireNonNull(amount, "amount");
        BigDecimal normalized = amount.setScale(SCALE, RoundingMode.HALF_UP);
        if (normalized.precision() > MAX_PRECISION) {
            throw new IllegalArgumentException("amount exceeds numeric(20,8) precision");
        }
        return normalized;
    }

    public static BigDecimal normalizeNonNegativeAmount(BigDecimal amount) {
        return DomainPreconditions.requireNonNegative(normalizeAmount(amount), "amount");
    }

    public boolean isNegative() {
        return amount.signum() < 0;
    }

    public boolean isZero() {
        return amount.signum() == 0;
    }

    public Money plus(Money other) {
        requireSameCurrency(other);
        return new Money(amount.add(other.amount), currency);
    }

    public Money minus(Money other) {
        requireSameCurrency(other);
        return new Money(amount.subtract(other.amount), currency);
    }

    public Money multiply(long factor) {
        DomainPreconditions.requireNonNegative(factor, "factor");
        return new Money(amount.multiply(BigDecimal.valueOf(factor)), currency);
    }

    private void requireSameCurrency(Money other) {
        DomainPreconditions.requireNonNull(other, "other");
        if (!currency.equals(other.currency)) {
            throw new IllegalArgumentException(
                    "currency mismatch: " + currency + " vs " + other.currency);
        }
    }

    @Override
    public int compareTo(Money other) {
        requireSameCurrency(other);
        return amount.compareTo(other.amount);
    }
}
