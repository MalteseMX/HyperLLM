package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.NewProvider;
import app.maltese.hyperllm.domain.catalog.NewProviderModel;
import app.maltese.hyperllm.domain.catalog.Provider;
import app.maltese.hyperllm.domain.catalog.ProviderModel;
import app.maltese.hyperllm.domain.catalog.ProviderRepository;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.persistence.jooq.tables.records.ProviderModelRecord;
import app.maltese.hyperllm.persistence.jooq.tables.records.ProviderRecord;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;
import tools.jackson.databind.ObjectMapper;

import java.net.URI;
import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.PROVIDER;
import static app.maltese.hyperllm.persistence.jooq.Tables.PROVIDER_MODEL;

@Repository
public final class JooqProviderRepository implements ProviderRepository {

    private final DSLContext dsl;
    private final ObjectMapper objectMapper;

    public JooqProviderRepository(DSLContext dsl, ObjectMapper objectMapper) {
        this.dsl = dsl;
        this.objectMapper = objectMapper;
    }

    @Override
    public Provider insert(NewProvider provider) {
        ProviderRecord record = dsl.insertInto(PROVIDER)
                .set(PROVIDER.NAME, provider.name())
                .set(PROVIDER.BASE_URL, provider.baseUrl().toString())
                .set(PROVIDER.CREDENTIAL_CIPHERTEXT,
                        provider.credential() == null ? null : provider.credential().ciphertext())
                .set(PROVIDER.CREDENTIAL_KEY_VERSION,
                        provider.credential() == null ? null : provider.credential().keyVersion())
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("provider insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<Provider> findById(UUID id) {
        return dsl.selectFrom(PROVIDER)
                .where(PROVIDER.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<Provider> findByName(String name) {
        return dsl.selectFrom(PROVIDER)
                .where(PROVIDER.NAME.eq(name))
                .fetchOptional(this::map);
    }

    @Override
    public List<Provider> findAll(int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(PROVIDER)
                .orderBy(PROVIDER.NAME, PROVIDER.ID)
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    @Override
    public Provider update(Provider provider) {
        ProviderRecord record = dsl.update(PROVIDER)
                .set(PROVIDER.NAME, provider.name())
                .set(PROVIDER.BASE_URL, provider.baseUrl().toString())
                .set(PROVIDER.CREDENTIAL_CIPHERTEXT,
                        provider.credential() == null ? null : provider.credential().ciphertext())
                .set(PROVIDER.CREDENTIAL_KEY_VERSION,
                        provider.credential() == null ? null : provider.credential().keyVersion())
                .set(PROVIDER.STATUS, JooqSupport.wire(provider.status()))
                .set(PROVIDER.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(PROVIDER.ID.eq(provider.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("provider not found: " + provider.id());
        }
        return map(record);
    }

    @Override
    public ProviderModel insertModel(NewProviderModel model) {
        ProviderModelRecord record = dsl.insertInto(PROVIDER_MODEL)
                .set(PROVIDER_MODEL.PROVIDER_ID, model.providerId())
                .set(PROVIDER_MODEL.UPSTREAM_MODEL, model.upstreamModel())
                .set(PROVIDER_MODEL.PROTOCOL, JooqSupport.wire(model.protocol()))
                .set(PROVIDER_MODEL.CAPABILITIES_JSON,
                        JooqSupport.toJson(model.capabilities().value(), objectMapper))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("provider_model insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<ProviderModel> findModelById(UUID id) {
        return dsl.selectFrom(PROVIDER_MODEL)
                .where(PROVIDER_MODEL.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public List<ProviderModel> listModels(UUID providerId) {
        return dsl.selectFrom(PROVIDER_MODEL)
                .where(PROVIDER_MODEL.PROVIDER_ID.eq(providerId))
                .orderBy(PROVIDER_MODEL.UPSTREAM_MODEL, PROVIDER_MODEL.PROTOCOL, PROVIDER_MODEL.ID)
                .fetch(this::map);
    }

    @Override
    public ProviderModel updateModel(ProviderModel model) {
        ProviderModelRecord record = dsl.update(PROVIDER_MODEL)
                .set(PROVIDER_MODEL.UPSTREAM_MODEL, model.upstreamModel())
                .set(PROVIDER_MODEL.PROTOCOL, JooqSupport.wire(model.protocol()))
                .set(PROVIDER_MODEL.CAPABILITIES_JSON,
                        JooqSupport.toJson(model.capabilities().value(), objectMapper))
                .set(PROVIDER_MODEL.STATUS, JooqSupport.wire(model.status()))
                .set(PROVIDER_MODEL.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(PROVIDER_MODEL.ID.eq(model.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("provider model not found: " + model.id());
        }
        return map(record);
    }

    private Provider map(ProviderRecord record) {
        EncryptedCredential credential = null;
        if (record.getCredentialCiphertext() != null) {
            credential = new EncryptedCredential(
                    record.getCredentialCiphertext(), record.getCredentialKeyVersion());
        }
        return new Provider(
                record.getId(),
                record.getName(),
                URI.create(record.getBaseUrl()),
                credential,
                JooqSupport.wire(CatalogStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }

    private ProviderModel map(ProviderModelRecord record) {
        JsonObject capabilities = JooqSupport.fromJson(record.getCapabilitiesJson(), objectMapper);
        return new ProviderModel(
                record.getId(),
                record.getProviderId(),
                record.getUpstreamModel(),
                JooqSupport.wire(UpstreamProtocol.class, record.getProtocol()),
                new ModelCapabilities(capabilities == null ? JsonObject.empty() : capabilities),
                JooqSupport.wire(CatalogStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }
}
