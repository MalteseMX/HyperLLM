package app.maltese.hyperllm.domain.audit;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.JsonObject;

import java.time.Instant;
import java.util.UUID;

public record AuditLog(
        UUID id,
        UUID workspaceId,
        AuditActor actor,
        String action,
        String objectType,
        String objectId,
        JsonObject before,
        JsonObject after,
        String ip,
        Instant createdAt
) {

    public AuditLog {
        id = DomainPreconditions.requireNonNull(id, "id");
        actor = DomainPreconditions.requireNonNull(actor, "actor");
        action = DomainPreconditions.requireNonBlank(action, "action");
        objectType = DomainPreconditions.requireNonBlank(objectType, "objectType");
        objectId = DomainPreconditions.requireNonBlank(objectId, "objectId");
        ip = DomainPreconditions.optionalNonBlank(ip, "ip");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
    }
}
