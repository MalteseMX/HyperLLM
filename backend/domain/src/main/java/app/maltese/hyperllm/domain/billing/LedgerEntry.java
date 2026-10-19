package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.UUID;

/**
 * Append-only ledger row. Amounts are stored without currency; the wallet
 * supplies the currency for the workspace.
 */
public record LedgerEntry(
        UUID id,
        long seq,
        UUID requestId,
        UUID walletId,
        UUID workspaceId,
        UUID priceVersionId,
        LedgerKind kind,
        LedgerDirection direction,
        TokenUsage usage,
        UsageSource usageSource,
        BigDecimal heldAmount,
        BigDecimal amount,
        Instant createdAt
) {

    public LedgerEntry {
        id = DomainPreconditions.requireNonNull(id, "id");
        DomainPreconditions.requireNonNegative(seq, "seq");
        requestId = DomainPreconditions.requireNonNull(requestId, "requestId");
        walletId = DomainPreconditions.requireNonNull(walletId, "walletId");
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        kind = DomainPreconditions.requireNonNull(kind, "kind");
        direction = DomainPreconditions.requireNonNull(direction, "direction");
        usage = DomainPreconditions.requireNonNull(usage, "usage");
        usageSource = DomainPreconditions.requireNonNull(usageSource, "usageSource");
        heldAmount = Money.normalizeNonNegativeAmount(heldAmount);
        amount = Money.normalizeNonNegativeAmount(amount);
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        validateShape(kind, direction, priceVersionId);
    }

    public BigDecimal signedAmount() {
        return signedAmount(kind, direction, amount);
    }

    static void validateShape(
            LedgerKind kind,
            LedgerDirection direction,
            UUID priceVersionId
    ) {
        if (kind == LedgerKind.REQUEST) {
            if (direction != LedgerDirection.DEBIT || priceVersionId == null) {
                throw new IllegalArgumentException(
                        "request ledger must be debit with a price version");
            }
        } else if (priceVersionId != null) {
            throw new IllegalArgumentException(
                    "adjustment ledger must not reference a price version");
        }
    }

    static BigDecimal signedAmount(
            LedgerKind kind,
            LedgerDirection direction,
            BigDecimal amount
    ) {
        if (kind == LedgerKind.ADJUSTMENT && direction == LedgerDirection.CREDIT) {
            return amount;
        }
        return amount.negate();
    }
}
