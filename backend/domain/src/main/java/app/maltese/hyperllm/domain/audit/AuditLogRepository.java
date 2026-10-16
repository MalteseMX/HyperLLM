package app.maltese.hyperllm.domain.audit;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface AuditLogRepository {

    AuditLog append(NewAuditLog log);

    Optional<AuditLog> findById(UUID id);

    List<AuditLog> findAll(int limit, int offset);

    List<AuditLog> listByWorkspace(UUID workspaceId, int limit, int offset);

    List<AuditLog> listByAdmin(UUID adminAccountId, int limit, int offset);

    List<AuditLog> listByUser(UUID userAccountId, int limit, int offset);
}
