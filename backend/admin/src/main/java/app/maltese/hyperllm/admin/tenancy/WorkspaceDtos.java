package app.maltese.hyperllm.admin.tenancy;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.UUID;

public final class WorkspaceDtos {

    private WorkspaceDtos() {
    }

    public record WorkspaceResponse(
            UUID id,
            String name,
            String slug,
            String status,
            boolean zdrEnabled,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateWorkspaceRequest(
            @NotBlank @Size(max = 120) String name,
            @NotBlank @Pattern(regexp = "[a-z0-9-]{1,64}") String slug,
            UUID ownerUserId,
            Boolean zdrEnabled
    ) {
    }

    public record UpdateWorkspaceRequest(
            @Size(max = 120) String name,
            @Pattern(regexp = "[a-z0-9-]{1,64}") String slug,
            @Pattern(regexp = "active|suspended|closed") String status,
            Boolean zdrEnabled
    ) {
    }

    public record WorkspaceMemberResponse(
            UUID workspaceId,
            UUID userId,
            String role,
            Instant createdAt
    ) {
    }

    public record AddWorkspaceMemberRequest(
            @NotNull UUID userId,
            @NotBlank @Pattern(regexp = "owner|admin|member") String role
    ) {
    }

    public record UpdateWorkspaceMemberRequest(
            @NotBlank @Pattern(regexp = "owner|admin|member") String role
    ) {
    }
}
