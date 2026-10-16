package app.maltese.hyperllm.console.application;

import app.maltese.hyperllm.common.crypto.ApiKeyGenerator;
import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.console.dto.ApiKeyDtos;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.apikey.ApiKey;
import app.maltese.hyperllm.domain.apikey.ApiKeyRepository;
import app.maltese.hyperllm.domain.apikey.ApiKeyStatus;
import app.maltese.hyperllm.domain.apikey.NewApiKey;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.tenancy.Project;
import app.maltese.hyperllm.domain.tenancy.ProjectRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRole;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class ApiKeyService {

    private final ApiKeyRepository apiKeys;
    private final ProjectRepository projects;
    private final WorkspaceRepository workspaces;
    private final AuditService audit;

    public ApiKeyService(
            ApiKeyRepository apiKeys,
            ProjectRepository projects,
            WorkspaceRepository workspaces,
            AuditService audit
    ) {
        this.apiKeys = apiKeys;
        this.projects = projects;
        this.workspaces = workspaces;
        this.audit = audit;
    }

    public List<ApiKeyDtos.ApiKeyResponse> list(UserPrincipal principal, UUID projectId) {
        Project project = loadProject(projectId);
        requireManager(project.workspaceId(), principal.id());
        return apiKeys.listByProject(projectId).stream()
                .map(ApiKeyService::map)
                .toList();
    }

    @Transactional
    public ApiKeyDtos.CreatedApiKeyResponse create(
            UserPrincipal principal,
            UUID projectId,
            ApiKeyDtos.CreateApiKeyRequest request
    ) {
        Project project = loadProject(projectId);
        requireManager(project.workspaceId(), principal.id());

        ApiKeyGenerator.GeneratedApiKey generated = ApiKeyGenerator.generate();
        ApiKey key = apiKeys.insert(new NewApiKey(
                project.workspaceId(),
                project.id(),
                request.name(),
                generated.prefix(),
                generated.hash(),
                request.expiresAt()));
        audit.record(
                principal,
                project.workspaceId(),
                "create",
                "api_key",
                key.id().toString(),
                null,
                json(key));
        return new ApiKeyDtos.CreatedApiKeyResponse(map(key), generated.plaintext());
    }

    @Transactional
    public ApiKeyDtos.ApiKeyResponse revoke(UserPrincipal principal, UUID apiKeyId) {
        ApiKey current = apiKeys.findById(apiKeyId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "api key not found"));
        Project project = loadProject(current.projectId());
        requireManager(project.workspaceId(), principal.id());
        if (current.status() == ApiKeyStatus.REVOKED) {
            return map(current);
        }
        ApiKey revoked = current.revoke(Instant.now());
        ApiKey saved = apiKeys.update(revoked);
        audit.record(
                principal,
                project.workspaceId(),
                "revoke",
                "api_key",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    private Project loadProject(UUID projectId) {
        return projects.findById(projectId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "project not found"));
    }

    private void requireManager(UUID workspaceId, UUID userId) {
        WorkspaceMember member = workspaces.findMember(workspaceId, userId)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.FORBIDDEN, "workspace membership required"));
        if (member.role() != WorkspaceRole.OWNER && member.role() != WorkspaceRole.ADMIN) {
            throw new ApiException(ErrorCode.FORBIDDEN, "workspace manager role required");
        }
    }

    private static ApiKeyDtos.ApiKeyResponse map(ApiKey key) {
        return new ApiKeyDtos.ApiKeyResponse(
                key.id(),
                key.workspaceId(),
                key.projectId(),
                key.name(),
                key.keyPrefix(),
                key.status().wireValue(),
                key.expiresAt(),
                key.lastUsedAt(),
                key.createdAt(),
                key.revokedAt());
    }

    private static JsonObject json(ApiKey key) {
        return ServiceSupport.json(Map.of(
                "id", key.id().toString(),
                "projectId", key.projectId().toString(),
                "name", key.name(),
                "keyPrefix", key.keyPrefix(),
                "status", key.status().wireValue()));
    }
}
