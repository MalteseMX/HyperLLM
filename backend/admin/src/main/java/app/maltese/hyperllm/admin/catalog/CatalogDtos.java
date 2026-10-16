package app.maltese.hyperllm.admin.catalog;

import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.Map;
import java.util.UUID;

public final class CatalogDtos {

    private CatalogDtos() {
    }

    public record ModelGroupResponse(
            UUID id,
            String name,
            String description,
            String routingStrategy,
            String status,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateModelGroupRequest(
            @NotBlank @Size(max = 120) String name,
            @Size(max = 500) String description,
            @Pattern(regexp = "priority_weighted|least_inflight|least_latency|cost_first|sticky_cache")
            String routingStrategy
    ) {
    }

    public record UpdateModelGroupRequest(
            @Size(max = 120) String name,
            @Size(max = 500) String description,
            @Pattern(regexp = "priority_weighted|least_inflight|least_latency|cost_first|sticky_cache")
            String routingStrategy,
            @Pattern(regexp = "active|disabled") String status
    ) {
    }

    public record DownstreamModelResponse(
            UUID id,
            UUID modelGroupId,
            String name,
            String displayName,
            Map<String, Object> capabilities,
            String status,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateDownstreamModelRequest(
            @NotBlank @Size(max = 120) String name,
            @Size(max = 120) String displayName,
            Map<String, Object> capabilities
    ) {
    }

    public record UpdateDownstreamModelRequest(
            @Size(max = 120) String name,
            @Size(max = 120) String displayName,
            Map<String, Object> capabilities,
            @Pattern(regexp = "active|disabled") String status
    ) {
    }

    public record RouteResponse(
            UUID id,
            UUID downstreamModelId,
            UUID providerModelId,
            int priority,
            int weight,
            Integer maxConcurrency,
            String status,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateRouteRequest(
            @NotNull UUID providerModelId,
            int priority,
            @Min(0) int weight,
            @Min(1) Integer maxConcurrency
    ) {
    }

    public record UpdateRouteRequest(
            Integer priority,
            @Min(0) Integer weight,
            @Min(1) Integer maxConcurrency,
            @Pattern(regexp = "active|disabled") String status
    ) {
    }
}
