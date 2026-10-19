package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.billing.NewWallet;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletBalance;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.billing.WalletStatus;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.persistence.jooq.tables.records.WalletBalanceRecord;
import app.maltese.hyperllm.persistence.jooq.tables.records.WalletRecord;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;

import java.math.BigDecimal;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.WALLET;
import static app.maltese.hyperllm.persistence.jooq.Tables.WALLET_BALANCE;

@Repository
public class JooqWalletRepository implements WalletRepository {

    private final DSLContext dsl;

    public JooqWalletRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public Wallet insert(NewWallet wallet) {
        WalletRecord record = dsl.transactionResult(configuration -> {
            DSLContext tx = DSL.using(configuration);
            WalletRecord inserted = tx.insertInto(WALLET)
                    .set(WALLET.WORKSPACE_ID, wallet.workspaceId())
                    .set(WALLET.CURRENCY, wallet.currency().code())
                    .returning()
                    .fetchOne();
            if (inserted == null) {
                throw new IllegalStateException("wallet insert returned no row");
            }
            tx.insertInto(WALLET_BALANCE)
                    .set(WALLET_BALANCE.WALLET_ID, inserted.getId())
                    .set(WALLET_BALANCE.BALANCE, BigDecimal.ZERO)
                    .set(WALLET_BALANCE.VERSION, 0L)
                    .set(WALLET_BALANCE.LAST_APPLIED_LEDGER_SEQ, 0L)
                    .execute();
            return inserted;
        });
        if (record == null) {
            throw new IllegalStateException("wallet transaction returned no row");
        }
        return map(record);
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
    public Optional<WalletBalance> findBalance(UUID walletId) {
        return dsl.selectFrom(WALLET_BALANCE)
                .where(WALLET_BALANCE.WALLET_ID.eq(walletId))
                .fetchOptional(this::map);
    }

    @Override
    public boolean applyLedger(UUID walletId, long ledgerSeq, BigDecimal amount) {
        return applyLedgerDelta(walletId, ledgerSeq, amount.negate());
    }

    @Override
    public boolean applyLedgerDelta(UUID walletId, long ledgerSeq, BigDecimal delta) {
        return dsl.update(WALLET_BALANCE)
                .set(WALLET_BALANCE.BALANCE, WALLET_BALANCE.BALANCE.plus(delta))
                .set(WALLET_BALANCE.VERSION, WALLET_BALANCE.VERSION.plus(1))
                .set(WALLET_BALANCE.LAST_APPLIED_LEDGER_SEQ, ledgerSeq)
                .set(WALLET_BALANCE.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(WALLET_BALANCE.WALLET_ID.eq(walletId))
                .and(WALLET_BALANCE.LAST_APPLIED_LEDGER_SEQ.lt(ledgerSeq))
                .execute() > 0;
    }

    private Wallet map(WalletRecord record) {
        return new Wallet(
                record.getId(),
                record.getWorkspaceId(),
                CurrencyCode.of(record.getCurrency()),
                JooqSupport.wire(WalletStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }

    private WalletBalance map(WalletBalanceRecord record) {
        return new WalletBalance(
                record.getWalletId(),
                record.getBalance(),
                record.getVersion(),
                record.getLastAppliedLedgerSeq(),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }
}
