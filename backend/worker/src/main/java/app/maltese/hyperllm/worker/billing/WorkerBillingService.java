package app.maltese.hyperllm.worker.billing;

import app.maltese.hyperllm.domain.billing.WalletBalance;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.math.BigDecimal;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class WorkerBillingService {

    private final WalletRepository wallets;

    public WorkerBillingService(WalletRepository wallets) {
        this.wallets = wallets;
    }

    @Transactional
    public Map<UUID, BigDecimal> applyBatch(List<LedgerEvent> events) {
        Map<UUID, Map<Long, LedgerEvent>> byWallet = new LinkedHashMap<>();
        for (LedgerEvent event : events) {
            byWallet.computeIfAbsent(event.walletId(), ignored -> new HashMap<>())
                    .putIfAbsent(event.seq(), event);
        }

        Map<UUID, BigDecimal> adjustments = new HashMap<>();
        byWallet.forEach((walletId, uniqueEvents) -> {
            WalletBalance balance = wallets.findBalance(walletId).orElse(null);
            long lastApplied = balance == null ? 0L : balance.lastAppliedLedgerSeq();

            long maxSeq = lastApplied;
            BigDecimal delta = BigDecimal.ZERO;
            BigDecimal adjustmentDelta = BigDecimal.ZERO;
            UUID workspaceId = null;
            for (LedgerEvent event : uniqueEvents.values()) {
                if (event.seq() <= lastApplied) {
                    continue;
                }
                maxSeq = Math.max(maxSeq, event.seq());
                delta = delta.add(event.signedAmount());
                workspaceId = event.workspaceId();
                if (event.adjustment()) {
                    adjustmentDelta = adjustmentDelta.add(event.signedAmount());
                }
            }
            if (maxSeq > lastApplied && workspaceId != null) {
                if (wallets.applyLedgerDelta(walletId, maxSeq, delta)) {
                    if (adjustmentDelta.signum() != 0) {
                        adjustments.merge(workspaceId, adjustmentDelta, BigDecimal::add);
                    }
                }
            }
        });
        return adjustments;
    }
}
