package app.maltese.hyperllm.console.tenancy;

import app.maltese.hyperllm.console.audit.AuditService;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.tenancy.NewProject;
import app.maltese.hyperllm.domain.tenancy.Project;
import app.maltese.hyperllm.domain.tenancy.ProjectRepository;
import app.maltese.hyperllm.domain.tenancy.ProjectStatus;
import app.maltese.hyperllm.domain.tenancy.WorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRole;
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

    public List<ProjectDtos.ProjectResponse> list(UserPrincipal principal, UUID workspaceId) {
        requireMember(workspaceId, principal.id());
        return projects.listByWorkspace(workspaceId).stream()
                .map(ProjectService::map)
                .toList();
    }

    public ProjectDtos.ProjectResponse get(UserPrincipal principal, UUID id) {
        Project project = load(id);
        requireMember(project.workspaceId(), principal.id());
        return map(project);
    }

    @Transactional
    public ProjectDtos.ProjectResponse create(
            UserPrincipal principal,
            UUID workspaceId,
            ProjectDtos.CreateProjectRequest request
    ) {
        requireManager(workspaceId, principal.id());
        Project project = projects.insert(
                new NewProject(workspaceId, request.name(), request.slug()));
        audit.record(
                principal,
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
            UserPrincipal principal,
            UUID id,
            ProjectDtos.UpdateProjectRequest request
    ) {
        Project current = load(id);
        requireManager(current.workspaceId(), principal.id());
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
                principal,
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

    private WorkspaceMember requireMember(UUID workspaceId, UUID userId) {
        workspaces.findById(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));
        return workspaces.findMember(workspaceId, userId)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.FORBIDDEN, "workspace membership required"));
    }

    private void requireManager(UUID workspaceId, UUID userId) {
        WorkspaceMember member = requireMember(workspaceId, userId);
        if (member.role() != WorkspaceRole.OWNER && member.role() != WorkspaceRole.ADMIN) {
            throw new ApiException(ErrorCode.FORBIDDEN, "workspace manager role required");
        }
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
