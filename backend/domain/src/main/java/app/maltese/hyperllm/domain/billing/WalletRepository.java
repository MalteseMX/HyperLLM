package app.maltese.hyperllm.domain.billing;

import java.math.BigDecimal;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;

public interface WalletRepository {

    Wallet insert(NewWallet wallet);

    Optional<Wallet> findById(UUID id);

    Optional<Wallet> findByWorkspaceId(UUID workspaceId);

    Wallet update(Wallet wallet);

    /**
     * Atomically applies a signed delta (negative for debit, positive for credit)
     * to a single wallet and increments its monotonic version.
     */
    Optional<Wallet> applyBalanceDelta(UUID walletId, BigDecimal delta);

    /**
     * Applies signed deltas across multiple wallets in deterministic wallet-ID order
     * within a single database batch.
     */
    void applyBalanceDeltas(Map<UUID, BigDecimal> deltas);
}
