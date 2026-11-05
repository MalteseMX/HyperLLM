package app.maltese.hyperllm.gateway.auth;

import app.maltese.hyperllm.domain.shared.CurrencyCode;

import java.util.UUID;

public record ApiKeyPrincipal(
        UUID apiKeyId,
        UUID workspaceId,
        UUID projectId,
        UUID walletId,
        CurrencyCode currency,
        boolean zdrEnabled
) {
}
