package app.maltese.hyperllm.admin.billing;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.UUID;

public final class PriceDtos {

    private PriceDtos() {
    }

    public record PriceVersionResponse(
            UUID id,
            String scope,
            UUID downstreamModelId,
            UUID providerModelId,
            String currency,
            String inputPerMillion,
            String outputPerMillion,
            String cacheReadPerMillion,
            String cacheWritePerMillion,
            Instant effectiveAt,
            Instant createdAt
    ) {
    }

    public record CreatePriceVersionRequest(
            @NotBlank @Pattern(regexp = "downstream|provider") String scope,
            UUID downstreamModelId,
            UUID providerModelId,
            @NotBlank @Pattern(regexp = "[A-Z]{3}") String currency,
            @NotBlank @Size(max = 40) String inputPerMillion,
            @NotBlank @Size(max = 40) String outputPerMillion,
            @NotBlank @Size(max = 40) String cacheReadPerMillion,
            @NotBlank @Size(max = 40) String cacheWritePerMillion,
            @NotNull Instant effectiveAt
    ) {
    }
}
