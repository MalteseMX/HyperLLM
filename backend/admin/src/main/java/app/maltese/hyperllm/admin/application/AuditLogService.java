package app.maltese.hyperllm.admin.application;

import app.maltese.hyperllm.admin.dto.AuditDtos;
import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.domain.audit.AuditActor;
import app.maltese.hyperllm.domain.audit.AuditLog;
import app.maltese.hyperllm.domain.audit.AuditLogRepository;
import app.maltese.hyperllm.domain.shared.JsonObject;
import org.springframework.stereotype.Service;

import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class AuditLogService {

    private final AuditLogRepository auditLogs;

    public AuditLogService(AuditLogRepository auditLogs) {
        this.auditLogs = auditLogs;
    }

    public PageResult<AuditDtos.AuditLogResponse> list(
            UUID workspaceId,
            String actorType,
            UUID actorId,
            PageRequest page
    ) {
        List<AuditLog> logs;
        if (workspaceId != null) {
            logs = auditLogs.listByWorkspace(workspaceId, page.limit(), page.offset());
        } else if (actorType != null && !actorType.isBlank()) {
            if (actorId == null) {
                throw new ApiException(ErrorCode.VALIDATION_FAILED, "actorId is required");
            }
            logs = switch (actorType) {
                case "admin" -> auditLogs.listByAdmin(actorId, page.limit(), page.offset());
                case "user" -> auditLogs.listByUser(actorId, page.limit(), page.offset());
                default -> throw new ApiException(
                        ErrorCode.VALIDATION_FAILED, "actorType must be admin or user");
            };
        } else {
            logs = auditLogs.findAll(page.limit(), page.offset());
        }

        List<AuditDtos.AuditLogResponse> items = logs.stream()
                .map(AuditLogService::map)
                .toList();
        return PageResult.of(items, page, null);
    }

    private static AuditDtos.AuditLogResponse map(AuditLog log) {
        String actorType;
        UUID actorId;
        if (log.actor() instanceof AuditActor.Admin admin) {
            actorType = "admin";
            actorId = admin.adminAccountId();
        } else if (log.actor() instanceof AuditActor.User user) {
            actorType = "user";
            actorId = user.userAccountId();
        } else {
            actorType = "platform";
            actorId = null;
        }
        return new AuditDtos.AuditLogResponse(
                log.id(),
                log.workspaceId(),
                actorType,
                actorId,
                log.action(),
                log.objectType(),
                log.objectId(),
                values(log.before()),
                values(log.after()),
                log.ip(),
                log.createdAt());
    }

    private static Map<String, Object> values(JsonObject object) {
        return object == null ? null : object.values();
    }
}
