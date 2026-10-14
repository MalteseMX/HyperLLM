package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

/**
 * Workspace wallet. v1 uses one wallet and one currency per workspace.
 */
public record Wallet(
        UUID id,
        UUID workspaceId,
        CurrencyCode currency,
        WalletStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public Wallet {
        id = DomainPreconditions.requireNonNull(id, "id");
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        currency = DomainPreconditions.requireNonNull(currency, "currency");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
