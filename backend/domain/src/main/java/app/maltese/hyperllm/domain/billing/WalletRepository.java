package app.maltese.hyperllm.domain.billing;

import java.math.BigDecimal;
import java.util.Optional;
import java.util.UUID;

public interface WalletRepository {

    Wallet insert(NewWallet wallet);

    Optional<Wallet> findById(UUID id);

    Optional<Wallet> findByWorkspaceId(UUID workspaceId);

    Wallet update(Wallet wallet);

    Optional<WalletBalance> findBalance(UUID walletId);

    /**
     * Applies a ledger amount if the wallet has not applied this seq yet.
     *
     * @return true if the row was updated, false if the seq was already applied
     */
    boolean applyLedger(UUID walletId, long ledgerSeq, BigDecimal amount);

    /**
     * Applies a signed delta (negative for debit, positive for credit).
     */
    boolean applyLedgerDelta(UUID walletId, long ledgerSeq, BigDecimal delta);
}
