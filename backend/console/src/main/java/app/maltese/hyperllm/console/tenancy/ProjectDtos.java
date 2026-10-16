package app.maltese.hyperllm.console.tenancy;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.UUID;

public final class ProjectDtos {

    private ProjectDtos() {
    }

    public record ProjectResponse(
            UUID id,
            UUID workspaceId,
            String name,
            String slug,
            String status,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateProjectRequest(
            @NotBlank @Size(max = 120) String name,
            @NotBlank @Pattern(regexp = "[a-z0-9-]{1,64}") String slug
    ) {
    }

    public record UpdateProjectRequest(
            @Size(max = 120) String name,
            @Pattern(regexp = "[a-z0-9-]{1,64}") String slug,
            @Pattern(regexp = "active|archived") String status
    ) {
    }
}
