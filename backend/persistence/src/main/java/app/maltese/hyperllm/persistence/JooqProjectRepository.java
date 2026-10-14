package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.tenancy.NewProject;
import app.maltese.hyperllm.domain.tenancy.Project;
import app.maltese.hyperllm.domain.tenancy.ProjectRepository;
import app.maltese.hyperllm.domain.tenancy.ProjectStatus;
import app.maltese.hyperllm.persistence.jooq.tables.records.ProjectRecord;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.PROJECT;

@Repository
public final class JooqProjectRepository implements ProjectRepository {

    private final DSLContext dsl;

    public JooqProjectRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public Project insert(NewProject project) {
        ProjectRecord record = dsl.insertInto(PROJECT)
                .set(PROJECT.WORKSPACE_ID, project.workspaceId())
                .set(PROJECT.NAME, project.name())
                .set(PROJECT.SLUG, project.slug())
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("project insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<Project> findById(UUID id) {
        return dsl.selectFrom(PROJECT)
                .where(PROJECT.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<Project> findByWorkspaceAndSlug(UUID workspaceId, String slug) {
        return dsl.selectFrom(PROJECT)
                .where(PROJECT.WORKSPACE_ID.eq(workspaceId))
                .and(PROJECT.SLUG.eq(slug))
                .fetchOptional(this::map);
    }

    @Override
    public List<Project> listByWorkspace(UUID workspaceId) {
        return dsl.selectFrom(PROJECT)
                .where(PROJECT.WORKSPACE_ID.eq(workspaceId))
                .orderBy(PROJECT.CREATED_AT, PROJECT.ID)
                .fetch(this::map);
    }

    @Override
    public Project update(Project project) {
        ProjectRecord record = dsl.update(PROJECT)
                .set(PROJECT.NAME, project.name())
                .set(PROJECT.SLUG, project.slug())
                .set(PROJECT.STATUS, JooqSupport.wire(project.status()))
                .set(PROJECT.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(PROJECT.ID.eq(project.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("project not found: " + project.id());
        }
        return map(record);
    }

    private Project map(ProjectRecord record) {
        return new Project(
                record.getId(),
                record.getWorkspaceId(),
                record.getName(),
                record.getSlug(),
                JooqSupport.wire(ProjectStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }
}
