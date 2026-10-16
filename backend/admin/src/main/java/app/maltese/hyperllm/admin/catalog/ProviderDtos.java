package app.maltese.hyperllm.admin.catalog;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.Map;
import java.util.UUID;

public final class ProviderDtos {

    private ProviderDtos() {
    }

    public record ProviderResponse(
            UUID id,
            String name,
            String baseUrl,
            boolean hasCredential,
            String status,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateProviderRequest(
            @NotBlank @Size(max = 120) String name,
            @NotBlank @Size(max = 2048) String baseUrl,
            @Size(max = 8192) String credential
    ) {
    }

    public record UpdateProviderRequest(
            @Size(max = 120) String name,
            @Size(max = 2048) String baseUrl,
            @Pattern(regexp = "active|disabled") String status
    ) {
    }

    public record SetCredentialRequest(@NotBlank @Size(max = 8192) String credential) {
    }

    public record ProviderModelResponse(
            UUID id,
            UUID providerId,
            String upstreamModel,
            String protocol,
            Map<String, Object> capabilities,
            String status,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateProviderModelRequest(
            @NotBlank @Size(max = 200) String upstreamModel,
            @NotBlank @Pattern(regexp = "openai_chat|openai_responses|anthropic_messages") String protocol,
            Map<String, Object> capabilities
    ) {
    }

    public record UpdateProviderModelRequest(
            @Size(max = 200) String upstreamModel,
            @Pattern(regexp = "openai_chat|openai_responses|anthropic_messages") String protocol,
            Map<String, Object> capabilities,
            @Pattern(regexp = "active|disabled") String status
    ) {
    }
}
