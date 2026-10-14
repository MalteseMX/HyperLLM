package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.util.UUID;

public record NewWorkspaceMember(
        UUID workspaceId,
        UUID userAccountId,
        WorkspaceRole role
) {

    public NewWorkspaceMember {
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        userAccountId = DomainPreconditions.requireNonNull(userAccountId, "userAccountId");
        role = DomainPreconditions.requireNonNull(role, "role");
    }
}
