package app.maltese.hyperllm.admin.billing;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;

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

    public record CreateWalletRequest(
            @NotBlank @Pattern(regexp = "[A-Z]{3}") String currency
    ) {
    }

    public record AdjustWalletRequest(
            @NotBlank @Pattern(regexp = "credit|debit") String direction,
            @NotBlank String amount
    ) {
    }
}
