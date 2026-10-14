package app.maltese.hyperllm.domain.billing;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface LedgerRepository {

    /**
     * Appends a ledger row. Duplicate request IDs return the existing row.
     */
    LedgerEntry append(NewLedgerEntry entry);

    Optional<LedgerEntry> findByRequestId(UUID requestId);

    List<LedgerEntry> findByWalletAfterSeq(UUID walletId, long afterSeq, int limit);
}
