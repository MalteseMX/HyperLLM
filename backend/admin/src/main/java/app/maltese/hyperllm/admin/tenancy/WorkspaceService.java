package app.maltese.hyperllm.admin.tenancy;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.domain.tenancy.NewWorkspace;
import app.maltese.hyperllm.domain.tenancy.NewWorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.Workspace;
import app.maltese.hyperllm.domain.tenancy.WorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRole;
import app.maltese.hyperllm.domain.tenancy.WorkspaceStatus;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import app.maltese.hyperllm.domain.shared.JsonObject;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class WorkspaceService {

    private final WorkspaceRepository workspaces;
    private final UserAccountRepository users;
    private final AuditService audit;

    public WorkspaceService(
            WorkspaceRepository workspaces,
            UserAccountRepository users,
            AuditService audit
    ) {
        this.workspaces = workspaces;
        this.users = users;
        this.audit = audit;
    }

    public PageResult<WorkspaceDtos.WorkspaceResponse> list(PageRequest page) {
        List<WorkspaceDtos.WorkspaceResponse> items = workspaces
                .findAll(page.limit(), page.offset())
                .stream()
                .map(WorkspaceService::map)
                .toList();
        return PageResult.of(items, page, null);
    }

    public List<WorkspaceDtos.WorkspaceResponse> listForUser(UUID userId) {
        users.findById(userId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "user account not found"));
        return workspaces.listForUser(userId).stream().map(WorkspaceService::map).toList();
    }

    public WorkspaceDtos.WorkspaceResponse get(UUID id) {
        return map(load(id));
    }

    @Transactional
    public WorkspaceDtos.WorkspaceResponse create(
            AdminPrincipal actor,
            WorkspaceDtos.CreateWorkspaceRequest request
    ) {
        Workspace workspace = workspaces.insert(new NewWorkspace(
                request.name(),
                request.slug(),
                Boolean.TRUE.equals(request.zdrEnabled())));
        audit.record(
                actor,
                workspace.id(),
                "create",
                "workspace",
                workspace.id().toString(),
                null,
                json(workspace));

        if (request.ownerUserId() != null) {
            requireUser(request.ownerUserId());
            WorkspaceMember member = workspaces.addMember(new NewWorkspaceMember(
                    workspace.id(), request.ownerUserId(), WorkspaceRole.OWNER));
            audit.record(
                    actor,
                    workspace.id(),
                    "create",
                    "workspace_member",
                    member.userAccountId().toString(),
                    null,
                    json(member));
        }
        return map(workspace);
    }

    @Transactional
    public WorkspaceDtos.WorkspaceResponse update(
            AdminPrincipal actor,
            UUID id,
            WorkspaceDtos.UpdateWorkspaceRequest request
    ) {
        Workspace current = load(id);
        Workspace updated = new Workspace(
                current.id(),
                request.name() == null ? current.name() : request.name(),
                request.slug() == null ? current.slug() : request.slug(),
                request.status() == null
                        ? current.status()
                        : WireEnums.fromWire(
                                WorkspaceStatus.class, request.status()),
                request.zdrEnabled() == null ? current.zdrEnabled() : request.zdrEnabled(),
                current.createdAt(),
                current.updatedAt());
        Workspace saved = workspaces.update(updated);
        audit.record(
                actor,
                saved.id(),
                "update",
                "workspace",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    public List<WorkspaceDtos.WorkspaceMemberResponse> listMembers(UUID workspaceId) {
        load(workspaceId);
        return workspaces.listMembers(workspaceId).stream()
                .map(WorkspaceService::map)
                .toList();
    }

    @Transactional
    public WorkspaceDtos.WorkspaceMemberResponse addMember(
            AdminPrincipal actor,
            UUID workspaceId,
            WorkspaceDtos.AddWorkspaceMemberRequest request
    ) {
        load(workspaceId);
        requireUser(request.userId());
        WorkspaceRole role = WireEnums.fromWire(
                WorkspaceRole.class, request.role());
        WorkspaceMember member = workspaces.addMember(
                new NewWorkspaceMember(workspaceId, request.userId(), role));
        audit.record(
                actor,
                workspaceId,
                "create",
                "workspace_member",
                member.userAccountId().toString(),
                null,
                json(member));
        return map(member);
    }

    @Transactional
    public WorkspaceDtos.WorkspaceMemberResponse updateMember(
            AdminPrincipal actor,
            UUID workspaceId,
            UUID userId,
            WorkspaceDtos.UpdateWorkspaceMemberRequest request
    ) {
        WorkspaceMember current = workspaces.findMember(workspaceId, userId)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "workspace member not found"));
        WorkspaceMember updated = workspaces.updateMemberRole(
                workspaceId,
                userId,
                WireEnums.fromWire(WorkspaceRole.class, request.role()));
        audit.record(
                actor,
                workspaceId,
                "update",
                "workspace_member",
                userId.toString(),
                json(current),
                json(updated));
        return map(updated);
    }

    @Transactional
    public void removeMember(AdminPrincipal actor, UUID workspaceId, UUID userId) {
        WorkspaceMember current = workspaces.findMember(workspaceId, userId)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "workspace member not found"));
        workspaces.removeMember(workspaceId, userId);
        audit.record(
                actor,
                workspaceId,
                "delete",
                "workspace_member",
                userId.toString(),
                json(current),
                null);
    }

    private Workspace load(UUID id) {
        return workspaces.findById(id)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));
    }

    private void requireUser(UUID userId) {
        users.findById(userId)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.VALIDATION_FAILED, "user account not found"));
    }

    static WorkspaceDtos.WorkspaceResponse map(Workspace workspace) {
        return new WorkspaceDtos.WorkspaceResponse(
                workspace.id(),
                workspace.name(),
                workspace.slug(),
                workspace.status().wireValue(),
                workspace.zdrEnabled(),
                workspace.createdAt(),
                workspace.updatedAt());
    }

    static WorkspaceDtos.WorkspaceMemberResponse map(WorkspaceMember member) {
        return new WorkspaceDtos.WorkspaceMemberResponse(
                member.workspaceId(),
                member.userAccountId(),
                member.role().wireValue(),
                member.createdAt());
    }

    private static JsonObject json(Workspace workspace) {
        return JsonObject.of(Map.of(
                "id", workspace.id().toString(),
                "name", workspace.name(),
                "slug", workspace.slug(),
                "status", workspace.status().wireValue(),
                "zdrEnabled", workspace.zdrEnabled()));
    }

    private static JsonObject json(WorkspaceMember member) {
        return JsonObject.of(Map.of(
                "workspaceId", member.workspaceId().toString(),
                "userId", member.userAccountId().toString(),
                "role", member.role().wireValue()));
    }
}
