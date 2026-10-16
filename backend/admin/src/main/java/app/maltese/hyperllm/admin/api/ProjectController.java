package app.maltese.hyperllm.admin.api;

import app.maltese.hyperllm.admin.application.ProjectService;
import app.maltese.hyperllm.admin.dto.ProjectDtos;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.response.ApiResponse;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.UUID;

@RestController
@RequestMapping("/v1/admin/projects")
public class ProjectController {

    private final ProjectService service;

    public ProjectController(ProjectService service) {
        this.service = service;
    }

    @GetMapping("/{id}")
    public ResponseEntity<ApiResponse<ProjectDtos.ProjectResponse>> get(@PathVariable UUID id) {
        return AdminResponses.ok(service.get(id));
    }

    @PatchMapping("/{id}")
    public ResponseEntity<ApiResponse<ProjectDtos.ProjectResponse>> update(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProjectDtos.UpdateProjectRequest request
    ) {
        return AdminResponses.ok(service.update(principal, id, request));
    }
}
