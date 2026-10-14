package app.maltese.hyperllm.domain.tenancy;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface ProjectRepository {

    Project insert(NewProject project);

    Optional<Project> findById(UUID id);

    Optional<Project> findByWorkspaceAndSlug(UUID workspaceId, String slug);

    List<Project> listByWorkspace(UUID workspaceId);

    Project update(Project project);
}
