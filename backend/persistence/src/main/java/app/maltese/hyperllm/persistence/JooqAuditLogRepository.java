package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.audit.AuditActor;
import app.maltese.hyperllm.domain.audit.AuditLog;
import app.maltese.hyperllm.domain.audit.AuditLogRepository;
import app.maltese.hyperllm.domain.audit.NewAuditLog;
import app.maltese.hyperllm.persistence.jooq.tables.records.AuditLogRecord;
import org.jooq.DSLContext;
import org.springframework.stereotype.Repository;
import tools.jackson.databind.ObjectMapper;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.AUDIT_LOG;

@Repository
public class JooqAuditLogRepository implements AuditLogRepository {

    private final DSLContext dsl;
    private final ObjectMapper objectMapper;

    public JooqAuditLogRepository(DSLContext dsl, ObjectMapper objectMapper) {
        this.dsl = dsl;
        this.objectMapper = objectMapper;
    }

    @Override
    public AuditLog append(NewAuditLog log) {
        UUID adminId = null;
        UUID userId = null;
        if (log.actor() instanceof AuditActor.Admin admin) {
            adminId = admin.adminAccountId();
        } else if (log.actor() instanceof AuditActor.User user) {
            userId = user.userAccountId();
        }

        AuditLogRecord record = dsl.insertInto(AUDIT_LOG)
                .set(AUDIT_LOG.WORKSPACE_ID, log.workspaceId())
                .set(AUDIT_LOG.ACTOR_ADMIN_ID, adminId)
                .set(AUDIT_LOG.ACTOR_USER_ID, userId)
                .set(AUDIT_LOG.ACTION, log.action())
                .set(AUDIT_LOG.OBJECT_TYPE, log.objectType())
                .set(AUDIT_LOG.OBJECT_ID, log.objectId())
                .set(AUDIT_LOG.BEFORE_JSON, JooqSupport.toJson(log.before(), objectMapper))
                .set(AUDIT_LOG.AFTER_JSON, JooqSupport.toJson(log.after(), objectMapper))
                .set(AUDIT_LOG.IP, JooqSupport.toInet(log.ip()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("audit_log insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<AuditLog> findById(UUID id) {
        return dsl.selectFrom(AUDIT_LOG)
                .where(AUDIT_LOG.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public List<AuditLog> findAll(int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(AUDIT_LOG)
                .orderBy(AUDIT_LOG.CREATED_AT.desc(), AUDIT_LOG.ID.desc())
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    @Override
    public List<AuditLog> listByWorkspace(UUID workspaceId, int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(AUDIT_LOG)
                .where(AUDIT_LOG.WORKSPACE_ID.eq(workspaceId))
                .orderBy(AUDIT_LOG.CREATED_AT.desc(), AUDIT_LOG.ID.desc())
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    @Override
    public List<AuditLog> listByAdmin(UUID adminAccountId, int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(AUDIT_LOG)
                .where(AUDIT_LOG.ACTOR_ADMIN_ID.eq(adminAccountId))
                .orderBy(AUDIT_LOG.CREATED_AT.desc(), AUDIT_LOG.ID.desc())
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    @Override
    public List<AuditLog> listByUser(UUID userAccountId, int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(AUDIT_LOG)
                .where(AUDIT_LOG.ACTOR_USER_ID.eq(userAccountId))
                .orderBy(AUDIT_LOG.CREATED_AT.desc(), AUDIT_LOG.ID.desc())
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    private AuditLog map(AuditLogRecord record) {
        AuditActor actor;
        if (record.getActorAdminId() != null) {
            actor = new AuditActor.Admin(record.getActorAdminId());
        } else if (record.getActorUserId() != null) {
            actor = new AuditActor.User(record.getActorUserId());
        } else {
            actor = new AuditActor.Platform();
        }
        return new AuditLog(
                record.getId(),
                record.getWorkspaceId(),
                actor,
                record.getAction(),
                record.getObjectType(),
                record.getObjectId(),
                JooqSupport.fromJson(record.getBeforeJson(), objectMapper),
                JooqSupport.fromJson(record.getAfterJson(), objectMapper),
                JooqSupport.fromInet(record.getIp()),
                JooqSupport.toInstant(record.getCreatedAt()));
    }
}
