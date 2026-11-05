package app.maltese.hyperllm.console.tenancy;

import jakarta.validation.constraints.NotBlank;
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
            @NotBlank @Pattern(regexp = "[a-z0-9-]{1,64}") String slug
    ) {
    }

    public record UpdateWorkspaceRequest(
            @Size(max = 120) String name,
            @Pattern(regexp = "[a-z0-9-]{1,64}") String slug
    ) {
    }

    public record MemberResponse(
            UUID workspaceId,
            UUID userId,
            String email,
            String displayName,
            String role,
            Instant createdAt
    ) {
    }

    public record AddMemberRequest(
            UUID userId,
            @Size(max = 320) String email,
            @NotBlank @Pattern(regexp = "owner|admin|member") String role
    ) {
    }

    public record UpdateMemberRequest(
            @NotBlank @Pattern(regexp = "owner|admin|member") String role
    ) {
    }
}
