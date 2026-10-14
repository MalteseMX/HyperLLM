package app.maltese.hyperllm.domain.account;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Emails;

import java.time.Instant;
import java.util.UUID;

/**
 * Platform administrator identity. Stored only in admin_account.
 */
public record AdminAccount(
        UUID id,
        String email,
        String displayName,
        String role,
        AdminAccountStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public AdminAccount {
        id = DomainPreconditions.requireNonNull(id, "id");
        email = Emails.normalize(email);
        displayName = DomainPreconditions.optionalNonBlank(displayName, "displayName");
        role = DomainPreconditions.requireNonBlank(role, "role");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
