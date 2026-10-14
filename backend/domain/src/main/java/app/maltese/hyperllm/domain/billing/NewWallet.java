package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.util.UUID;

public record NewWallet(UUID workspaceId, CurrencyCode currency) {

    public NewWallet {
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        currency = DomainPreconditions.requireNonNull(currency, "currency");
    }
}
