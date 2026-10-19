package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Money;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.UUID;

/**
 * Materialized wallet balance. It may be negative after settlement.
 */
public record WalletBalance(
        UUID walletId,
        BigDecimal balance,
        long version,
        long lastAppliedLedgerSeq,
        Instant updatedAt
) {

    public WalletBalance {
        walletId = DomainPreconditions.requireNonNull(walletId, "walletId");
        balance = Money.normalizeAmount(balance);
        DomainPreconditions.requireNonNegative(version, "version");
        DomainPreconditions.requireNonNegative(lastAppliedLedgerSeq, "lastAppliedLedgerSeq");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }

    /**
     * Applies a ledger entry in seq order. Replayed entries are ignored.
     */
    public WalletBalance apply(LedgerEntry entry, Instant appliedAt) {
        DomainPreconditions.requireNonNull(entry, "entry");
        DomainPreconditions.requireNonNull(appliedAt, "appliedAt");
        if (!walletId.equals(entry.walletId())) {
            throw new IllegalArgumentException("ledger entry belongs to another wallet");
        }
        if (entry.seq() <= lastAppliedLedgerSeq) {
            return this;
        }
        return new WalletBalance(
                walletId,
                balance.add(entry.signedAmount()),
                version + 1,
                entry.seq(),
                appliedAt);
    }
}
