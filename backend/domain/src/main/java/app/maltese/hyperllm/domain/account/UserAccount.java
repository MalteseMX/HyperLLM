package app.maltese.hyperllm.domain.account;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Emails;

import java.time.Instant;
import java.util.UUID;

/**
 * End-user identity. Stored only in user_account.
 */
public record UserAccount(
        UUID id,
        String email,
        String displayName,
        UserAccountStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public UserAccount {
        id = DomainPreconditions.requireNonNull(id, "id");
        email = Emails.normalize(email);
        displayName = DomainPreconditions.optionalNonBlank(displayName, "displayName");
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }
}
