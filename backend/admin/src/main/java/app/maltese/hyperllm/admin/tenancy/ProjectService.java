package app.maltese.hyperllm.admin.tenancy;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.tenancy.NewProject;
import app.maltese.hyperllm.domain.tenancy.Project;
import app.maltese.hyperllm.domain.tenancy.ProjectRepository;
import app.maltese.hyperllm.domain.tenancy.ProjectStatus;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class ProjectService {

    private final ProjectRepository projects;
    private final WorkspaceRepository workspaces;
    private final AuditService audit;

    public ProjectService(
            ProjectRepository projects,
            WorkspaceRepository workspaces,
            AuditService audit
    ) {
        this.projects = projects;
        this.workspaces = workspaces;
        this.audit = audit;
    }

    public List<ProjectDtos.ProjectResponse> list(UUID workspaceId) {
        requireWorkspace(workspaceId);
        return projects.listByWorkspace(workspaceId).stream()
                .map(ProjectService::map)
                .toList();
    }

    public ProjectDtos.ProjectResponse get(UUID id) {
        return map(load(id));
    }

    @Transactional
    public ProjectDtos.ProjectResponse create(
            AdminPrincipal actor,
            UUID workspaceId,
            ProjectDtos.CreateProjectRequest request
    ) {
        requireWorkspace(workspaceId);
        Project project = projects.insert(new NewProject(
                workspaceId, request.name(), request.slug()));
        audit.record(
                actor,
                workspaceId,
                "create",
                "project",
                project.id().toString(),
                null,
                json(project));
        return map(project);
    }

    @Transactional
    public ProjectDtos.ProjectResponse update(
            AdminPrincipal actor,
            UUID id,
            ProjectDtos.UpdateProjectRequest request
    ) {
        Project current = load(id);
        Project updated = new Project(
                current.id(),
                current.workspaceId(),
                request.name() == null ? current.name() : request.name(),
                request.slug() == null ? current.slug() : request.slug(),
                request.status() == null
                        ? current.status()
                        : WireEnums.fromWire(ProjectStatus.class, request.status()),
                current.createdAt(),
                current.updatedAt());
        Project saved = projects.update(updated);
        audit.record(
                actor,
                saved.workspaceId(),
                "update",
                "project",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    private Project load(UUID id) {
        return projects.findById(id)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "project not found"));
    }

    private void requireWorkspace(UUID workspaceId) {
        workspaces.findById(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));
    }

    static ProjectDtos.ProjectResponse map(Project project) {
        return new ProjectDtos.ProjectResponse(
                project.id(),
                project.workspaceId(),
                project.name(),
                project.slug(),
                project.status().wireValue(),
                project.createdAt(),
                project.updatedAt());
    }

    private static JsonObject json(Project project) {
        return JsonObject.of(Map.of(
                "id", project.id().toString(),
                "workspaceId", project.workspaceId().toString(),
                "name", project.name(),
                "slug", project.slug(),
                "status", project.status().wireValue()));
    }
}
