package app.maltese.hyperllm.admin.tenancy;

import app.maltese.hyperllm.admin.web.AdminResponses;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.admin.response.ApiResponse;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import java.util.List;
import java.util.UUID;

@RestController
@RequestMapping("/v1/admin/workspaces")
public class WorkspaceController {

    private final WorkspaceService workspaceService;
    private final ProjectService projectService;

    public WorkspaceController(
            WorkspaceService workspaceService,
            ProjectService projectService
    ) {
        this.workspaceService = workspaceService;
        this.projectService = projectService;
    }

    @GetMapping
    public ResponseEntity<ApiResponse<PageResult<WorkspaceDtos.WorkspaceResponse>>> list(
            @RequestParam(required = false) Integer limit,
            @RequestParam(required = false) Integer offset
    ) {
        return AdminResponses.ok(workspaceService.list(PageRequest.of(limit, offset)));
    }

    @GetMapping("/by-user/{userId}")
    public ResponseEntity<ApiResponse<List<WorkspaceDtos.WorkspaceResponse>>> forUser(
            @PathVariable UUID userId
    ) {
        return AdminResponses.ok(workspaceService.listForUser(userId));
    }

    @PostMapping
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceResponse>> create(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @Valid @RequestBody WorkspaceDtos.CreateWorkspaceRequest request
    ) {
        WorkspaceDtos.WorkspaceResponse workspace = workspaceService.create(principal, request);
        return AdminResponses.created(workspace, "/v1/admin/workspaces/" + workspace.id());
    }

    @GetMapping("/{id}")
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceResponse>> get(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(workspaceService.get(id));
    }

    @PatchMapping("/{id}")
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceResponse>> update(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody WorkspaceDtos.UpdateWorkspaceRequest request
    ) {
        return AdminResponses.ok(workspaceService.update(principal, id, request));
    }

    @GetMapping("/{id}/members")
    public ResponseEntity<ApiResponse<List<WorkspaceDtos.WorkspaceMemberResponse>>> members(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(workspaceService.listMembers(id));
    }

    @PostMapping("/{id}/members")
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceMemberResponse>> addMember(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody WorkspaceDtos.AddWorkspaceMemberRequest request
    ) {
        WorkspaceDtos.WorkspaceMemberResponse member =
                workspaceService.addMember(principal, id, request);
        return AdminResponses.created(member, "/v1/admin/workspaces/" + id + "/members/" + member.userId());
    }

    @PatchMapping("/{id}/members/{userId}")
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceMemberResponse>> updateMember(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @PathVariable UUID userId,
            @Valid @RequestBody WorkspaceDtos.UpdateWorkspaceMemberRequest request
    ) {
        return AdminResponses.ok(workspaceService.updateMember(principal, id, userId, request));
    }

    @DeleteMapping("/{id}/members/{userId}")
    public ResponseEntity<Void> removeMember(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @PathVariable UUID userId
    ) {
        workspaceService.removeMember(principal, id, userId);
        return AdminResponses.noContent();
    }

    @GetMapping("/{id}/projects")
    public ResponseEntity<ApiResponse<List<ProjectDtos.ProjectResponse>>> projects(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(projectService.list(id));
    }

    @PostMapping("/{id}/projects")
    public ResponseEntity<ApiResponse<ProjectDtos.ProjectResponse>> createProject(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProjectDtos.CreateProjectRequest request
    ) {
        ProjectDtos.ProjectResponse project = projectService.create(principal, id, request);
        return AdminResponses.created(project, "/v1/admin/projects/" + project.id());
    }
}
