package app.maltese.hyperllm.domain.audit;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.util.UUID;

/**
 * Audit actor. Admin and user identities are deliberately distinct, matching
 * the two nullable actor columns in audit_log.
 */
public sealed interface AuditActor
        permits AuditActor.Admin, AuditActor.User, AuditActor.Platform {

    record Admin(UUID adminAccountId) implements AuditActor {
        public Admin {
            DomainPreconditions.requireNonNull(adminAccountId, "adminAccountId");
        }
    }

    record User(UUID userAccountId) implements AuditActor {
        public User {
            DomainPreconditions.requireNonNull(userAccountId, "userAccountId");
        }
    }

    record Platform() implements AuditActor {
    }
}
