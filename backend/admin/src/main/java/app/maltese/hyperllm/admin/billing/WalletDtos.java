package app.maltese.hyperllm.admin.billing;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import java.time.Instant;
import java.util.List;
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
            long lastAppliedLedgerSeq,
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

    public record UsageResponse(
            long inputTokens,
            long outputTokens,
            long cacheReadTokens,
            long cacheWriteTokens
    ) {
    }

    public record LedgerEntryResponse(
            UUID id,
            long seq,
            UUID requestId,
            UUID walletId,
            UUID workspaceId,
            UUID priceVersionId,
            String kind,
            String direction,
            UsageResponse usage,
            String usageSource,
            String heldAmount,
            String amount,
            Instant createdAt
    ) {
    }

    public record LedgerSliceResponse(
            List<LedgerEntryResponse> items,
            Long nextAfterSeq
    ) {
    }
}
