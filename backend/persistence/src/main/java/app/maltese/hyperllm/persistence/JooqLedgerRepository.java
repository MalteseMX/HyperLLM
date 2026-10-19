package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.billing.LedgerDirection;
import app.maltese.hyperllm.domain.billing.LedgerEntry;
import app.maltese.hyperllm.domain.billing.LedgerKind;
import app.maltese.hyperllm.domain.billing.LedgerRepository;
import app.maltese.hyperllm.domain.billing.NewLedgerEntry;
import app.maltese.hyperllm.domain.billing.UsageSource;
import app.maltese.hyperllm.domain.shared.TokenUsage;
import app.maltese.hyperllm.persistence.jooq.tables.records.LedgerRecord;
import org.jooq.DSLContext;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.LEDGER;

@Repository
public class JooqLedgerRepository implements LedgerRepository {

    private final DSLContext dsl;

    public JooqLedgerRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public LedgerEntry append(NewLedgerEntry entry) {
        LedgerRecord inserted = dsl.insertInto(LEDGER)
                .set(LEDGER.REQUEST_ID, entry.requestId())
                .set(LEDGER.WALLET_ID, entry.walletId())
                .set(LEDGER.WORKSPACE_ID, entry.workspaceId())
                .set(LEDGER.PRICE_VERSION_ID, entry.priceVersionId())
                .set(LEDGER.KIND, JooqSupport.wire(entry.kind()))
                .set(LEDGER.DIRECTION, JooqSupport.wire(entry.direction()))
                .set(LEDGER.INPUT_TOKENS, entry.usage().inputTokens())
                .set(LEDGER.OUTPUT_TOKENS, entry.usage().outputTokens())
                .set(LEDGER.CACHE_READ_TOKENS, entry.usage().cacheReadTokens())
                .set(LEDGER.CACHE_WRITE_TOKENS, entry.usage().cacheWriteTokens())
                .set(LEDGER.USAGE_SOURCE, JooqSupport.wire(entry.usageSource()))
                .set(LEDGER.HELD_AMOUNT, entry.heldAmount())
                .set(LEDGER.AMOUNT, entry.amount())
                .onConflict(LEDGER.REQUEST_ID)
                .doNothing()
                .returning()
                .fetchOne();
        if (inserted != null) {
            return map(inserted);
        }

        LedgerEntry existing = findByRequestId(entry.requestId())
                .orElseThrow(() -> new IllegalStateException(
                        "ledger conflict but no existing row for request " + entry.requestId()));
        if (!sameBusinessFields(existing, entry)) {
            throw new IllegalStateException(
                    "ledger request already exists with different amounts: " + entry.requestId());
        }
        return existing;
    }

    @Override
    public Optional<LedgerEntry> findByRequestId(UUID requestId) {
        return dsl.selectFrom(LEDGER)
                .where(LEDGER.REQUEST_ID.eq(requestId))
                .fetchOptional(this::map);
    }

    @Override
    public List<LedgerEntry> findByWalletAfterSeq(UUID walletId, long afterSeq, int limit) {
        JooqSupport.requirePage(limit, 0);
        return dsl.selectFrom(LEDGER)
                .where(LEDGER.WALLET_ID.eq(walletId))
                .and(LEDGER.SEQ.gt(afterSeq))
                .orderBy(LEDGER.SEQ)
                .limit(limit)
                .fetch(this::map);
    }

    private boolean sameBusinessFields(LedgerEntry existing, NewLedgerEntry entry) {
        return existing.walletId().equals(entry.walletId())
                && existing.workspaceId().equals(entry.workspaceId())
                && java.util.Objects.equals(existing.priceVersionId(), entry.priceVersionId())
                && existing.kind() == entry.kind()
                && existing.direction() == entry.direction()
                && existing.usage().equals(entry.usage())
                && existing.usageSource() == entry.usageSource()
                && existing.heldAmount().compareTo(entry.heldAmount()) == 0
                && existing.amount().compareTo(entry.amount()) == 0;
    }

    private LedgerEntry map(LedgerRecord record) {
        return new LedgerEntry(
                record.getId(),
                record.getSeq(),
                record.getRequestId(),
                record.getWalletId(),
                record.getWorkspaceId(),
                record.getPriceVersionId(),
                JooqSupport.wire(LedgerKind.class, record.getKind()),
                JooqSupport.wire(LedgerDirection.class, record.getDirection()),
                new TokenUsage(
                        record.getInputTokens(),
                        record.getOutputTokens(),
                        record.getCacheReadTokens(),
                        record.getCacheWriteTokens()),
                JooqSupport.wire(UsageSource.class, record.getUsageSource()),
                record.getHeldAmount(),
                record.getAmount(),
                JooqSupport.toInstant(record.getCreatedAt()));
    }
}
