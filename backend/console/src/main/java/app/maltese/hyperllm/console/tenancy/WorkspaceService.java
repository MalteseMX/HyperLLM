package app.maltese.hyperllm.console.tenancy;

import app.maltese.hyperllm.console.audit.AuditService;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.shared.Emails;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.tenancy.NewWorkspace;
import app.maltese.hyperllm.domain.tenancy.NewWorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.Workspace;
import app.maltese.hyperllm.domain.tenancy.WorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRole;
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

    public List<WorkspaceDtos.WorkspaceResponse> list(UserPrincipal principal) {
        return workspaces.listForUser(principal.id()).stream()
                .map(WorkspaceService::map)
                .toList();
    }

    public WorkspaceDtos.WorkspaceResponse get(UserPrincipal principal, UUID workspaceId) {
        requireMember(workspaceId, principal.id());
        return map(load(workspaceId));
    }

    @Transactional
    public WorkspaceDtos.WorkspaceResponse create(
            UserPrincipal principal,
            WorkspaceDtos.CreateWorkspaceRequest request
    ) {
        Workspace workspace = workspaces.insert(
                new NewWorkspace(request.name(), request.slug()));
        workspaces.addMember(new NewWorkspaceMember(
                workspace.id(), principal.id(), WorkspaceRole.OWNER));
        audit.record(
                principal,
                workspace.id(),
                "create",
                "workspace",
                workspace.id().toString(),
                null,
                json(workspace));
        return map(workspace);
    }

    @Transactional
    public WorkspaceDtos.WorkspaceResponse update(
            UserPrincipal principal,
            UUID workspaceId,
            WorkspaceDtos.UpdateWorkspaceRequest request
    ) {
        requireManager(workspaceId, principal.id());
        Workspace current = load(workspaceId);
        Workspace updated = new Workspace(
                current.id(),
                request.name() == null ? current.name() : request.name(),
                request.slug() == null ? current.slug() : request.slug(),
                current.status(),
                current.zdrEnabled(),
                current.createdAt(),
                current.updatedAt());
        Workspace saved = workspaces.update(updated);
        audit.record(
                principal,
                saved.id(),
                "update",
                "workspace",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    public List<WorkspaceDtos.MemberResponse> listMembers(
            UserPrincipal principal,
            UUID workspaceId
    ) {
        requireMember(workspaceId, principal.id());
        return workspaces.listMembers(workspaceId).stream()
                .map(this::mapMember)
                .toList();
    }

    @Transactional
    public WorkspaceDtos.MemberResponse addMember(
            UserPrincipal principal,
            UUID workspaceId,
            WorkspaceDtos.AddMemberRequest request
    ) {
        WorkspaceMember actor = requireManager(workspaceId, principal.id());
        WorkspaceRole role = WireEnums.fromWire(WorkspaceRole.class, request.role());
        if (role == WorkspaceRole.OWNER && actor.role() != WorkspaceRole.OWNER) {
            throw new ApiException(ErrorCode.FORBIDDEN, "only an owner can grant owner");
        }
        if ((request.userId() == null) == (request.email() == null || request.email().isBlank())) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "provide a user ID or email");
        }
        UserAccount account;
        if (request.userId() != null) {
            account = users.findById(request.userId())
                    .orElseThrow(() -> new ApiException(ErrorCode.VALIDATION_FAILED, "user account not found"));
        } else {
            String email;
            try {
                email = Emails.normalize(request.email());
            } catch (IllegalArgumentException exception) {
                throw new ApiException(ErrorCode.VALIDATION_FAILED, "invalid email");
            }
            account = users.findByEmail(email)
                    .orElseThrow(() -> new ApiException(ErrorCode.VALIDATION_FAILED, "user account not found"));
        }
        WorkspaceMember member = workspaces.addMember(
                new NewWorkspaceMember(workspaceId, account.id(), role));
        audit.record(
                principal,
                workspaceId,
                "create",
                "workspace_member",
                member.userAccountId().toString(),
                null,
                json(member));
        return mapMember(member);
    }

    @Transactional
    public WorkspaceDtos.MemberResponse updateMember(
            UserPrincipal principal,
            UUID workspaceId,
            UUID userId,
            WorkspaceDtos.UpdateMemberRequest request
    ) {
        WorkspaceMember actor = requireManager(workspaceId, principal.id());
        WorkspaceMember current = requireMember(workspaceId, userId);
        WorkspaceRole role = WireEnums.fromWire(WorkspaceRole.class, request.role());
        if ((current.role() == WorkspaceRole.OWNER || role == WorkspaceRole.OWNER)
                && actor.role() != WorkspaceRole.OWNER) {
            throw new ApiException(ErrorCode.FORBIDDEN, "only an owner can change owner membership");
        }
        if (current.role() == WorkspaceRole.OWNER && role != WorkspaceRole.OWNER) {
            ensureAnotherOwner(workspaceId);
        }
        WorkspaceMember updated = workspaces.updateMemberRole(workspaceId, userId, role);
        audit.record(
                principal,
                workspaceId,
                "update",
                "workspace_member",
                userId.toString(),
                json(current),
                json(updated));
        return mapMember(updated);
    }

    @Transactional
    public void removeMember(UserPrincipal principal, UUID workspaceId, UUID userId) {
        WorkspaceMember actor = requireManager(workspaceId, principal.id());
        WorkspaceMember current = requireMember(workspaceId, userId);
        if (current.role() == WorkspaceRole.OWNER) {
            if (actor.role() != WorkspaceRole.OWNER) {
                throw new ApiException(ErrorCode.FORBIDDEN, "only an owner can remove an owner");
            }
            ensureAnotherOwner(workspaceId);
        }
        workspaces.removeMember(workspaceId, userId);
        audit.record(
                principal,
                workspaceId,
                "delete",
                "workspace_member",
                userId.toString(),
                json(current),
                null);
    }

    private Workspace load(UUID workspaceId) {
        return workspaces.findById(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));
    }

    private WorkspaceMember requireMember(UUID workspaceId, UUID userId) {
        load(workspaceId);
        return workspaces.findMember(workspaceId, userId)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.FORBIDDEN, "workspace membership required"));
    }

    private WorkspaceMember requireManager(UUID workspaceId, UUID userId) {
        WorkspaceMember member = requireMember(workspaceId, userId);
        if (member.role() != WorkspaceRole.OWNER && member.role() != WorkspaceRole.ADMIN) {
            throw new ApiException(ErrorCode.FORBIDDEN, "workspace manager role required");
        }
        return member;
    }

    private void ensureAnotherOwner(UUID workspaceId) {
        long owners = workspaces.listMembers(workspaceId).stream()
                .filter(member -> member.role() == WorkspaceRole.OWNER)
                .count();
        if (owners <= 1) {
            throw new ApiException(
                    ErrorCode.UNPROCESSABLE_ENTITY,
                    "workspace must retain at least one owner");
        }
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

    private WorkspaceDtos.MemberResponse mapMember(WorkspaceMember member) {
        UserAccount account = users.findById(member.userAccountId())
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "user account not found"));
        return new WorkspaceDtos.MemberResponse(
                member.workspaceId(),
                member.userAccountId(),
                account.email(),
                account.displayName(),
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
