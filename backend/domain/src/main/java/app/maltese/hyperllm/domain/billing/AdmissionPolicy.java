package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.math.BigDecimal;

/**
 * System-level admission rule shared with the Redis Lua script.
 *
 * <p>A negative available balance rejects all new holds, regardless of the
 * system limit. Otherwise the estimated cost must fit within available plus
 * the system limit.
 */
public final class AdmissionPolicy {

    private AdmissionPolicy() {
    }

    public static boolean canReserve(
            BigDecimal available,
            BigDecimal systemLimit,
            BigDecimal estimatedCost
    ) {
        DomainPreconditions.requireNonNull(available, "available");
        DomainPreconditions.requireNonNegative(systemLimit, "systemLimit");
        DomainPreconditions.requireNonNegative(estimatedCost, "estimatedCost");
        if (available.signum() < 0) {
            return false;
        }
        return available.add(systemLimit).compareTo(estimatedCost) >= 0;
    }
}
