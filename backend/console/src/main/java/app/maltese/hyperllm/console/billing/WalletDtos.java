package app.maltese.hyperllm.console.billing;

import java.time.Instant;
import java.util.UUID;

public final class WalletDtos {

    private WalletDtos() {
    }

    public record WalletResponse(
            UUID id,
            UUID workspaceId,
            String currency,
            String status,
            String balance,
            long version,
            Instant createdAt,
            Instant updatedAt
    ) {
    }
}
