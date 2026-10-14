package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.billing.NewPriceVersion;
import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.billing.PriceVersionRepository;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.persistence.jooq.tables.records.PriceVersionRecord;
import org.jooq.Condition;
import org.jooq.DSLContext;
import org.springframework.stereotype.Repository;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.PRICE_VERSION;

@Repository
public final class JooqPriceVersionRepository implements PriceVersionRepository {

    private final DSLContext dsl;

    public JooqPriceVersionRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public PriceVersion insert(NewPriceVersion priceVersion) {
        PriceVersionRecord record = dsl.insertInto(PRICE_VERSION)
                .set(PRICE_VERSION.SCOPE, JooqSupport.wire(priceVersion.scope()))
                .set(PRICE_VERSION.DOWNSTREAM_MODEL_ID, priceVersion.downstreamModelId())
                .set(PRICE_VERSION.PROVIDER_MODEL_ID, priceVersion.providerModelId())
                .set(PRICE_VERSION.CURRENCY, priceVersion.currency().code())
                .set(PRICE_VERSION.INPUT_PER_MILLION, priceVersion.inputPerMillion().amount())
                .set(PRICE_VERSION.OUTPUT_PER_MILLION, priceVersion.outputPerMillion().amount())
                .set(PRICE_VERSION.CACHE_READ_PER_MILLION, priceVersion.cacheReadPerMillion().amount())
                .set(PRICE_VERSION.CACHE_WRITE_PER_MILLION, priceVersion.cacheWritePerMillion().amount())
                .set(PRICE_VERSION.EFFECTIVE_AT, JooqSupport.toOffsetDateTime(priceVersion.effectiveAt()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("price_version insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<PriceVersion> findById(UUID id) {
        return dsl.selectFrom(PRICE_VERSION)
                .where(PRICE_VERSION.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<PriceVersion> findEffective(PriceScope scope, UUID targetId, Instant at) {
        return dsl.selectFrom(PRICE_VERSION)
                .where(targetCondition(scope, targetId))
                .and(PRICE_VERSION.EFFECTIVE_AT.le(JooqSupport.toOffsetDateTime(at)))
                .orderBy(PRICE_VERSION.EFFECTIVE_AT.desc(),
                        PRICE_VERSION.CREATED_AT.desc(),
                        PRICE_VERSION.ID.desc())
                .limit(1)
                .fetchOptional(this::map);
    }

    @Override
    public List<PriceVersion> listByTarget(PriceScope scope, UUID targetId) {
        return dsl.selectFrom(PRICE_VERSION)
                .where(targetCondition(scope, targetId))
                .orderBy(PRICE_VERSION.EFFECTIVE_AT.desc(),
                        PRICE_VERSION.CREATED_AT.desc(),
                        PRICE_VERSION.ID.desc())
                .fetch(this::map);
    }

    private Condition targetCondition(PriceScope scope, UUID targetId) {
        Condition scopeCondition = PRICE_VERSION.SCOPE.eq(JooqSupport.wire(scope));
        return scope == PriceScope.DOWNSTREAM
                ? scopeCondition.and(PRICE_VERSION.DOWNSTREAM_MODEL_ID.eq(targetId))
                : scopeCondition.and(PRICE_VERSION.PROVIDER_MODEL_ID.eq(targetId));
    }

    private PriceVersion map(PriceVersionRecord record) {
        CurrencyCode currency = CurrencyCode.of(record.getCurrency());
        return new PriceVersion(
                record.getId(),
                JooqSupport.wire(PriceScope.class, record.getScope()),
                record.getDownstreamModelId(),
                record.getProviderModelId(),
                currency,
                Money.of(record.getInputPerMillion(), currency),
                Money.of(record.getOutputPerMillion(), currency),
                Money.of(record.getCacheReadPerMillion(), currency),
                Money.of(record.getCacheWritePerMillion(), currency),
                JooqSupport.toInstant(record.getEffectiveAt()),
                JooqSupport.toInstant(record.getCreatedAt()));
    }
}
