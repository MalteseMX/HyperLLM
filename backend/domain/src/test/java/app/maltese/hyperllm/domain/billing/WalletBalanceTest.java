package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.TokenUsage;
import org.junit.jupiter.api.Test;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class WalletBalanceTest {

    private static final Instant NOW = Instant.parse("2026-01-01T00:00:00Z");

    @Test
    void deductsAmountAndAdvancesSequence() {
        UUID walletId = UUID.randomUUID();
        WalletBalance balance = new WalletBalance(
                walletId, new BigDecimal("10"), 0, 0, NOW);
        LedgerEntry entry = entry(walletId, 2, "3");

        WalletBalance updated = balance.apply(entry, NOW);

        assertThat(updated.balance()).isEqualByComparingTo("7");
        assertThat(updated.version()).isEqualTo(1);
        assertThat(updated.lastAppliedLedgerSeq()).isEqualTo(2);
    }

    @Test
    void ignoresReplayedEntry() {
        UUID walletId = UUID.randomUUID();
        WalletBalance balance = new WalletBalance(
                walletId, new BigDecimal("7"), 1, 2, NOW);

        WalletBalance updated = balance.apply(entry(walletId, 2, "3"), NOW);

        assertThat(updated).isSameAs(balance);
    }

    @Test
    void allowsBalanceToBecomeNegative() {
        UUID walletId = UUID.randomUUID();
        WalletBalance balance = new WalletBalance(
                walletId, new BigDecimal("0.01"), 0, 0, NOW);

        WalletBalance updated = balance.apply(entry(walletId, 1, "0.02"), NOW);

        assertThat(updated.balance()).isEqualByComparingTo("-0.01");
    }

    @Test
    void rejectsEntryFromAnotherWallet() {
        WalletBalance balance = new WalletBalance(
                UUID.randomUUID(), BigDecimal.ZERO, 0, 0, NOW);

        assertThatThrownBy(() -> balance.apply(entry(UUID.randomUUID(), 1, "1"), NOW))
                .isInstanceOf(IllegalArgumentException.class);
    }

    private static LedgerEntry entry(UUID walletId, long seq, String amount) {
        return new LedgerEntry(
                UUID.randomUUID(),
                seq,
                UUID.randomUUID(),
                walletId,
                UUID.randomUUID(),
                UUID.randomUUID(),
                LedgerKind.REQUEST,
                LedgerDirection.DEBIT,
                TokenUsage.empty(),
                UsageSource.UPSTREAM,
                BigDecimal.ZERO,
                new BigDecimal(amount),
                NOW);
    }
}
