package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.time.Instant;
import java.util.UUID;

/**
 * Membership links a user account to a workspace. Administrators are never
 * members through this table.
 */
public record WorkspaceMember(
        UUID workspaceId,
        UUID userAccountId,
        WorkspaceRole role,
        Instant createdAt
) {

    public WorkspaceMember {
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        userAccountId = DomainPreconditions.requireNonNull(userAccountId, "userAccountId");
        role = DomainPreconditions.requireNonNull(role, "role");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
    }
}
