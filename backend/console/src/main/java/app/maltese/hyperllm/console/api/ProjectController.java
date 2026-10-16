package app.maltese.hyperllm.console.api;

import app.maltese.hyperllm.common.response.ApiResponse;
import app.maltese.hyperllm.console.application.ApiKeyService;
import app.maltese.hyperllm.console.application.ProjectService;
import app.maltese.hyperllm.console.dto.ApiKeyDtos;
import app.maltese.hyperllm.console.dto.ProjectDtos;
import app.maltese.hyperllm.console.security.UserPrincipal;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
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
@RequestMapping("/v1/console/projects")
public class ProjectController {

    private final ProjectService projectService;
    private final ApiKeyService apiKeyService;

    public ProjectController(ProjectService projectService, ApiKeyService apiKeyService) {
        this.projectService = projectService;
        this.apiKeyService = apiKeyService;
    }

    @GetMapping("/{id}")
    public ResponseEntity<ApiResponse<ProjectDtos.ProjectResponse>> get(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id
    ) {
        return ConsoleResponses.ok(projectService.get(principal, id));
    }

    @PatchMapping("/{id}")
    public ResponseEntity<ApiResponse<ProjectDtos.ProjectResponse>> update(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProjectDtos.UpdateProjectRequest request
    ) {
        return ConsoleResponses.ok(projectService.update(principal, id, request));
    }

    @GetMapping("/{id}/api-keys")
    public ResponseEntity<ApiResponse<List<ApiKeyDtos.ApiKeyResponse>>> apiKeys(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id
    ) {
        return ConsoleResponses.ok(apiKeyService.list(principal, id));
    }

    @PostMapping("/{id}/api-keys")
    public ResponseEntity<ApiResponse<ApiKeyDtos.CreatedApiKeyResponse>> createApiKey(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ApiKeyDtos.CreateApiKeyRequest request
    ) {
        ApiKeyDtos.CreatedApiKeyResponse key = apiKeyService.create(principal, id, request);
        return ConsoleResponses.created(
                key, "/v1/console/projects/" + id + "/api-keys/" + key.key().id());
    }
}
