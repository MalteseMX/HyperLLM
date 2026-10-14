package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.apikey.ApiKey;
import app.maltese.hyperllm.domain.apikey.ApiKeyRepository;
import app.maltese.hyperllm.domain.apikey.ApiKeyStatus;
import app.maltese.hyperllm.domain.apikey.NewApiKey;
import app.maltese.hyperllm.persistence.jooq.tables.records.ApiKeyRecord;
import org.jooq.DSLContext;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.API_KEY;

@Repository
public final class JooqApiKeyRepository implements ApiKeyRepository {

    private final DSLContext dsl;

    public JooqApiKeyRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public ApiKey insert(NewApiKey apiKey) {
        ApiKeyRecord record = dsl.insertInto(API_KEY)
                .set(API_KEY.WORKSPACE_ID, apiKey.workspaceId())
                .set(API_KEY.PROJECT_ID, apiKey.projectId())
                .set(API_KEY.NAME, apiKey.name())
                .set(API_KEY.KEY_PREFIX, apiKey.keyPrefix())
                .set(API_KEY.KEY_HASH, apiKey.keyHash())
                .set(API_KEY.EXPIRES_AT, JooqSupport.toOffsetDateTime(apiKey.expiresAt()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("api_key insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<ApiKey> findById(UUID id) {
        return dsl.selectFrom(API_KEY)
                .where(API_KEY.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<ApiKey> findByKeyHash(String keyHash) {
        return dsl.selectFrom(API_KEY)
                .where(API_KEY.KEY_HASH.eq(keyHash))
                .fetchOptional(this::map);
    }

    @Override
    public List<ApiKey> listByProject(UUID projectId) {
        return dsl.selectFrom(API_KEY)
                .where(API_KEY.PROJECT_ID.eq(projectId))
                .orderBy(API_KEY.CREATED_AT, API_KEY.ID)
                .fetch(this::map);
    }

    @Override
    public ApiKey update(ApiKey apiKey) {
        ApiKeyRecord record = dsl.update(API_KEY)
                .set(API_KEY.NAME, apiKey.name())
                .set(API_KEY.STATUS, JooqSupport.wire(apiKey.status()))
                .set(API_KEY.EXPIRES_AT, JooqSupport.toOffsetDateTime(apiKey.expiresAt()))
                .set(API_KEY.LAST_USED_AT, JooqSupport.toOffsetDateTime(apiKey.lastUsedAt()))
                .set(API_KEY.REVOKED_AT, JooqSupport.toOffsetDateTime(apiKey.revokedAt()))
                .where(API_KEY.ID.eq(apiKey.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("api key not found: " + apiKey.id());
        }
        return map(record);
    }

    private ApiKey map(ApiKeyRecord record) {
        return new ApiKey(
                record.getId(),
                record.getWorkspaceId(),
                record.getProjectId(),
                record.getName(),
                record.getKeyPrefix(),
                record.getKeyHash(),
                JooqSupport.wire(ApiKeyStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getExpiresAt()),
                JooqSupport.toInstant(record.getLastUsedAt()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getRevokedAt()));
    }
}
