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
        priceVersionId = DomainPreconditions.requireNonNull(priceVersionId, "priceVersionId");
        usage = DomainPreconditions.requireNonNull(usage, "usage");
        usageSource = DomainPreconditions.requireNonNull(usageSource, "usageSource");
        heldAmount = Money.normalizeNonNegativeAmount(heldAmount);
        amount = Money.normalizeNonNegativeAmount(amount);
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
    }
}
