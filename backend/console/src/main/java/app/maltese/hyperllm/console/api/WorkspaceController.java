package app.maltese.hyperllm.console.api;

import app.maltese.hyperllm.common.response.ApiResponse;
import app.maltese.hyperllm.console.application.ProjectService;
import app.maltese.hyperllm.console.application.WorkspaceService;
import app.maltese.hyperllm.console.dto.ProjectDtos;
import app.maltese.hyperllm.console.dto.WorkspaceDtos;
import app.maltese.hyperllm.console.security.UserPrincipal;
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
import org.springframework.web.bind.annotation.RestController;

import java.util.List;
import java.util.UUID;

@RestController
@RequestMapping("/v1/console/workspaces")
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
    public ResponseEntity<ApiResponse<List<WorkspaceDtos.WorkspaceResponse>>> list(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal
    ) {
        return ConsoleResponses.ok(workspaceService.list(principal));
    }

    @PostMapping
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceResponse>> create(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @Valid @RequestBody WorkspaceDtos.CreateWorkspaceRequest request
    ) {
        WorkspaceDtos.WorkspaceResponse workspace = workspaceService.create(principal, request);
        return ConsoleResponses.created(workspace, "/v1/console/workspaces/" + workspace.id());
    }

    @GetMapping("/{id}")
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceResponse>> get(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id
    ) {
        return ConsoleResponses.ok(workspaceService.get(principal, id));
    }

    @PatchMapping("/{id}")
    public ResponseEntity<ApiResponse<WorkspaceDtos.WorkspaceResponse>> update(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody WorkspaceDtos.UpdateWorkspaceRequest request
    ) {
        return ConsoleResponses.ok(workspaceService.update(principal, id, request));
    }

    @GetMapping("/{id}/members")
    public ResponseEntity<ApiResponse<List<WorkspaceDtos.MemberResponse>>> members(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id
    ) {
        return ConsoleResponses.ok(workspaceService.listMembers(principal, id));
    }

    @PostMapping("/{id}/members")
    public ResponseEntity<ApiResponse<WorkspaceDtos.MemberResponse>> addMember(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody WorkspaceDtos.AddMemberRequest request
    ) {
        WorkspaceDtos.MemberResponse member = workspaceService.addMember(principal, id, request);
        return ConsoleResponses.created(
                member, "/v1/console/workspaces/" + id + "/members/" + member.userId());
    }

    @PatchMapping("/{id}/members/{userId}")
    public ResponseEntity<ApiResponse<WorkspaceDtos.MemberResponse>> updateMember(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id,
            @PathVariable UUID userId,
            @Valid @RequestBody WorkspaceDtos.UpdateMemberRequest request
    ) {
        return ConsoleResponses.ok(workspaceService.updateMember(principal, id, userId, request));
    }

    @DeleteMapping("/{id}/members/{userId}")
    public ResponseEntity<Void> removeMember(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id,
            @PathVariable UUID userId
    ) {
        workspaceService.removeMember(principal, id, userId);
        return ConsoleResponses.noContent();
    }

    @GetMapping("/{id}/projects")
    public ResponseEntity<ApiResponse<List<ProjectDtos.ProjectResponse>>> projects(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id
    ) {
        return ConsoleResponses.ok(projectService.list(principal, id));
    }

    @PostMapping("/{id}/projects")
    public ResponseEntity<ApiResponse<ProjectDtos.ProjectResponse>> createProject(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProjectDtos.CreateProjectRequest request
    ) {
        ProjectDtos.ProjectResponse project = projectService.create(principal, id, request);
        return ConsoleResponses.created(project, "/v1/console/projects/" + project.id());
    }
}
