package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;

import java.math.BigDecimal;
import java.util.UUID;

public record NewLedgerEntry(
        UUID requestId,
        UUID walletId,
        UUID workspaceId,
        UUID priceVersionId,
        LedgerKind kind,
        LedgerDirection direction,
        TokenUsage usage,
        UsageSource usageSource,
        BigDecimal heldAmount,
        BigDecimal amount
) {

    public NewLedgerEntry {
        requestId = DomainPreconditions.requireNonNull(requestId, "requestId");
        walletId = DomainPreconditions.requireNonNull(walletId, "walletId");
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        kind = DomainPreconditions.requireNonNull(kind, "kind");
        direction = DomainPreconditions.requireNonNull(direction, "direction");
        usage = DomainPreconditions.requireNonNull(usage, "usage");
        usageSource = DomainPreconditions.requireNonNull(usageSource, "usageSource");
        heldAmount = Money.normalizeNonNegativeAmount(heldAmount);
        amount = Money.normalizeNonNegativeAmount(amount);
        LedgerEntry.validateShape(kind, direction, priceVersionId);
    }

    public BigDecimal signedAmount() {
        return LedgerEntry.signedAmount(kind, direction, amount);
    }
}
