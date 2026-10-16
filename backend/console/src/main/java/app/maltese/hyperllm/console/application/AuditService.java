package app.maltese.hyperllm.console.application;

import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.audit.AuditActor;
import app.maltese.hyperllm.domain.audit.AuditLogRepository;
import app.maltese.hyperllm.domain.audit.NewAuditLog;
import app.maltese.hyperllm.domain.shared.JsonObject;
import org.springframework.stereotype.Service;

import java.util.UUID;

@Service
public class AuditService {

    private final AuditLogRepository auditLogs;

    public AuditService(AuditLogRepository auditLogs) {
        this.auditLogs = auditLogs;
    }

    public void record(
            UserPrincipal actor,
            UUID workspaceId,
            String action,
            String objectType,
            String objectId,
            JsonObject before,
            JsonObject after
    ) {
        auditLogs.append(new NewAuditLog(
                workspaceId,
                new AuditActor.User(actor.id()),
                action,
                objectType,
                objectId,
                before,
                after,
                null));
    }
}
