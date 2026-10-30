package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.billing.NewWallet;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.billing.WalletStatus;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.persistence.jooq.tables.records.WalletRecord;
import org.jooq.DSLContext;
import org.jooq.Query;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;

import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.WALLET;

@Repository
public class JooqWalletRepository implements WalletRepository {

    private final DSLContext dsl;

    public JooqWalletRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public Wallet insert(NewWallet wallet) {
        WalletRecord inserted = dsl.insertInto(WALLET)
                .set(WALLET.WORKSPACE_ID, wallet.workspaceId())
                .set(WALLET.CURRENCY, wallet.currency().code())
                .set(WALLET.BALANCE, BigDecimal.ZERO)
                .set(WALLET.VERSION, 0L)
                .returning()
                .fetchOne();
        if (inserted == null) {
            throw new IllegalStateException("wallet insert returned no row");
        }
        return map(inserted);
    }

    @Override
    public Optional<Wallet> findById(UUID id) {
        return dsl.selectFrom(WALLET)
                .where(WALLET.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<Wallet> findByWorkspaceId(UUID workspaceId) {
        return dsl.selectFrom(WALLET)
                .where(WALLET.WORKSPACE_ID.eq(workspaceId))
                .fetchOptional(this::map);
    }

    @Override
    public Wallet update(Wallet wallet) {
        WalletRecord record = dsl.update(WALLET)
                .set(WALLET.CURRENCY, wallet.currency().code())
                .set(WALLET.STATUS, JooqSupport.wire(wallet.status()))
                .set(WALLET.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(WALLET.ID.eq(wallet.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("wallet not found: " + wallet.id());
        }
        return map(record);
    }

    @Override
    public Optional<Wallet> applyBalanceDelta(UUID walletId, BigDecimal delta) {
        return dsl.update(WALLET)
                .set(WALLET.BALANCE, WALLET.BALANCE.plus(delta))
                .set(WALLET.VERSION, WALLET.VERSION.plus(1))
                .set(WALLET.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(WALLET.ID.eq(walletId))
                .returning()
                .fetchOptional(this::map);
    }

    @Override
    public void applyBalanceDeltas(Map<UUID, BigDecimal> deltas) {
        if (deltas == null || deltas.isEmpty()) {
            return;
        }
        List<Map.Entry<UUID, BigDecimal>> ordered = deltas.entrySet().stream()
                .filter(entry -> entry.getValue() != null && entry.getValue().signum() != 0)
                .sorted(Comparator.comparing(Map.Entry::getKey))
                .toList();
        if (ordered.isEmpty()) {
            return;
        }
        List<Query> queries = new ArrayList<>(ordered.size());
        for (Map.Entry<UUID, BigDecimal> entry : ordered) {
            queries.add(dsl.update(WALLET)
                    .set(WALLET.BALANCE, WALLET.BALANCE.plus(entry.getValue()))
                    .set(WALLET.VERSION, WALLET.VERSION.plus(1))
                    .set(WALLET.UPDATED_AT, DSL.currentOffsetDateTime())
                    .where(WALLET.ID.eq(entry.getKey())));
        }
        dsl.batch(queries).execute();
    }

    private Wallet map(WalletRecord record) {
        return new Wallet(
                record.getId(),
                record.getWorkspaceId(),
                CurrencyCode.of(record.getCurrency()),
                JooqSupport.wire(WalletStatus.class, record.getStatus()),
                record.getBalance(),
                record.getVersion(),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }
}
