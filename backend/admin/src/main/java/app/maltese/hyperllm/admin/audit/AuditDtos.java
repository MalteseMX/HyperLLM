package app.maltese.hyperllm.admin.audit;

import java.time.Instant;
import java.util.Map;
import java.util.UUID;

public final class AuditDtos {

    private AuditDtos() {
    }

    public record AuditLogResponse(
            UUID id,
            UUID workspaceId,
            String actorType,
            UUID actorId,
            String action,
            String objectType,
            String objectId,
            Map<String, Object> before,
            Map<String, Object> after,
            String ip,
            Instant createdAt
    ) {
    }
}
