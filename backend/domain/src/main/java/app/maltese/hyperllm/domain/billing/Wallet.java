package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Money;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.UUID;

/**
 * Workspace wallet with its persisted balance and monotonic version.
 * v1 uses one wallet and one currency per workspace.
 */
public record Wallet(
        UUID id,
        UUID workspaceId,
        CurrencyCode currency,
        WalletStatus status,
        BigDecimal balance,
        long version,
        Instant createdAt,
        Instant updatedAt
) {

    public Wallet {
        id = DomainPreconditions.requireNonNull(id, "id");
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        currency = DomainPreconditions.requireNonNull(currency, "currency");
        status = DomainPreconditions.requireNonNull(status, "status");
        balance = Money.normalizeAmount(balance);
        DomainPreconditions.requireNonNegative(version, "version");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
