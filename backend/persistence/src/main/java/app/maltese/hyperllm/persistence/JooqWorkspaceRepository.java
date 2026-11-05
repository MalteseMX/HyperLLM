package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.tenancy.NewWorkspace;
import app.maltese.hyperllm.domain.tenancy.NewWorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.Workspace;
import app.maltese.hyperllm.domain.tenancy.WorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRole;
import app.maltese.hyperllm.domain.tenancy.WorkspaceStatus;
import app.maltese.hyperllm.persistence.jooq.tables.records.WorkspaceMemberRecord;
import app.maltese.hyperllm.persistence.jooq.tables.records.WorkspaceRecord;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.WORKSPACE;
import static app.maltese.hyperllm.persistence.jooq.Tables.WORKSPACE_MEMBER;

@Repository
public class JooqWorkspaceRepository implements WorkspaceRepository {

    private final DSLContext dsl;

    public JooqWorkspaceRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public Workspace insert(NewWorkspace workspace) {
        WorkspaceRecord record = dsl.insertInto(WORKSPACE)
                .set(WORKSPACE.NAME, workspace.name())
                .set(WORKSPACE.SLUG, workspace.slug())
                .set(WORKSPACE.ZDR_ENABLED, workspace.zdrEnabled())
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("workspace insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<Workspace> findById(UUID id) {
        return dsl.selectFrom(WORKSPACE)
                .where(WORKSPACE.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<Workspace> findBySlug(String slug) {
        return dsl.selectFrom(WORKSPACE)
                .where(WORKSPACE.SLUG.eq(slug))
                .fetchOptional(this::map);
    }

    @Override
    public List<Workspace> findAll(int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(WORKSPACE)
                .orderBy(WORKSPACE.CREATED_AT, WORKSPACE.ID)
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    @Override
    public List<Workspace> listForUser(UUID userAccountId) {
        return dsl.select(WORKSPACE.fields())
                .from(WORKSPACE)
                .join(WORKSPACE_MEMBER)
                .on(WORKSPACE.ID.eq(WORKSPACE_MEMBER.WORKSPACE_ID))
                .where(WORKSPACE_MEMBER.USER_ACCOUNT_ID.eq(userAccountId))
                .orderBy(WORKSPACE.CREATED_AT, WORKSPACE.ID)
                .fetch(record -> map(record.into(WORKSPACE)));
    }

    @Override
    public Workspace update(Workspace workspace) {
        WorkspaceRecord record = dsl.update(WORKSPACE)
                .set(WORKSPACE.NAME, workspace.name())
                .set(WORKSPACE.SLUG, workspace.slug())
                .set(WORKSPACE.STATUS, JooqSupport.wire(workspace.status()))
                .set(WORKSPACE.ZDR_ENABLED, workspace.zdrEnabled())
                .set(WORKSPACE.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(WORKSPACE.ID.eq(workspace.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("workspace not found: " + workspace.id());
        }
        return map(record);
    }

    @Override
    public WorkspaceMember addMember(NewWorkspaceMember member) {
        WorkspaceMemberRecord record = dsl.insertInto(WORKSPACE_MEMBER)
                .set(WORKSPACE_MEMBER.WORKSPACE_ID, member.workspaceId())
                .set(WORKSPACE_MEMBER.USER_ACCOUNT_ID, member.userAccountId())
                .set(WORKSPACE_MEMBER.ROLE, JooqSupport.wire(member.role()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("workspace_member insert returned no row");
        }
        return map(record);
    }

    @Override
    public WorkspaceMember updateMemberRole(
            UUID workspaceId, UUID userAccountId, WorkspaceRole role) {
        WorkspaceMemberRecord record = dsl.update(WORKSPACE_MEMBER)
                .set(WORKSPACE_MEMBER.ROLE, JooqSupport.wire(role))
                .where(WORKSPACE_MEMBER.WORKSPACE_ID.eq(workspaceId))
                .and(WORKSPACE_MEMBER.USER_ACCOUNT_ID.eq(userAccountId))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("workspace member not found");
        }
        return map(record);
    }

    @Override
    public Optional<WorkspaceMember> findMember(UUID workspaceId, UUID userAccountId) {
        return dsl.selectFrom(WORKSPACE_MEMBER)
                .where(WORKSPACE_MEMBER.WORKSPACE_ID.eq(workspaceId))
                .and(WORKSPACE_MEMBER.USER_ACCOUNT_ID.eq(userAccountId))
                .fetchOptional(this::map);
    }

    @Override
    public List<WorkspaceMember> listMembers(UUID workspaceId) {
        return dsl.selectFrom(WORKSPACE_MEMBER)
                .where(WORKSPACE_MEMBER.WORKSPACE_ID.eq(workspaceId))
                .orderBy(WORKSPACE_MEMBER.CREATED_AT, WORKSPACE_MEMBER.USER_ACCOUNT_ID)
                .fetch(this::map);
    }

    @Override
    public boolean removeMember(UUID workspaceId, UUID userAccountId) {
        return dsl.deleteFrom(WORKSPACE_MEMBER)
                .where(WORKSPACE_MEMBER.WORKSPACE_ID.eq(workspaceId))
                .and(WORKSPACE_MEMBER.USER_ACCOUNT_ID.eq(userAccountId))
                .execute() > 0;
    }

    private Workspace map(WorkspaceRecord record) {
        return new Workspace(
                record.getId(),
                record.getName(),
                record.getSlug(),
                JooqSupport.wire(WorkspaceStatus.class, record.getStatus()),
                Boolean.TRUE.equals(record.getZdrEnabled()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }

    private WorkspaceMember map(WorkspaceMemberRecord record) {
        return new WorkspaceMember(
                record.getWorkspaceId(),
                record.getUserAccountId(),
                JooqSupport.wire(WorkspaceRole.class, record.getRole()),
                JooqSupport.toInstant(record.getCreatedAt()));
    }
}
