package app.maltese.hyperllm.domain.billing;

import org.junit.jupiter.api.Test;

import java.math.BigDecimal;

import static org.assertj.core.api.Assertions.assertThat;

class AdmissionPolicyTest {

    @Test
    void acceptsCostWithinAvailable() {
        assertThat(AdmissionPolicy.canReserve(
                new BigDecimal("10"), BigDecimal.ZERO, new BigDecimal("10")))
                .isTrue();
    }

    @Test
    void rejectsCostAboveAvailableWhenNoSystemLimit() {
        assertThat(AdmissionPolicy.canReserve(
                new BigDecimal("10"), BigDecimal.ZERO, new BigDecimal("10.00000001")))
                .isFalse();
    }

    @Test
    void rejectsAllHoldsWhenBalanceIsNegative() {
        assertThat(AdmissionPolicy.canReserve(
                new BigDecimal("-0.02"), new BigDecimal("100"), new BigDecimal("1")))
                .isFalse();
    }

    @Test
    void allowsSystemLimitToExtendAdmission() {
        assertThat(AdmissionPolicy.canReserve(
                new BigDecimal("1"), new BigDecimal("5"), new BigDecimal("6")))
                .isTrue();
    }
}
