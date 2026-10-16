package app.maltese.hyperllm.domain.tenancy;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface WorkspaceRepository {

    Workspace insert(NewWorkspace workspace);

    Optional<Workspace> findById(UUID id);

    Optional<Workspace> findBySlug(String slug);

    List<Workspace> findAll(int limit, int offset);

    List<Workspace> listForUser(UUID userAccountId);

    Workspace update(Workspace workspace);

    WorkspaceMember addMember(NewWorkspaceMember member);

    WorkspaceMember updateMemberRole(UUID workspaceId, UUID userAccountId, WorkspaceRole role);

    Optional<WorkspaceMember> findMember(UUID workspaceId, UUID userAccountId);

    List<WorkspaceMember> listMembers(UUID workspaceId);

    boolean removeMember(UUID workspaceId, UUID userAccountId);
}
