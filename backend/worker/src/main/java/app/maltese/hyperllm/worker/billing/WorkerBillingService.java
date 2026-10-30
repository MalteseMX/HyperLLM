package app.maltese.hyperllm.worker.billing;

import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.math.BigDecimal;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class WorkerBillingService {

    private final WalletRepository wallets;

    public WorkerBillingService(WalletRepository wallets) {
        this.wallets = wallets;
    }

    /**
     * Aggregates settlement debits per wallet across the consumed Kafka batch
     * and applies them in one database transaction.
     */
    @Transactional
    public void applyBatch(List<BillingSettlementEvent> events) {
        if (events == null || events.isEmpty()) {
            return;
        }
        Map<UUID, BigDecimal> deltas = new HashMap<>();
        for (BillingSettlementEvent event : events) {
            if (event == null || event.amount() == null || event.amount().signum() == 0) {
                continue;
            }
            deltas.merge(event.walletId(), event.amount().negate(), BigDecimal::add);
        }
        if (!deltas.isEmpty()) {
            wallets.applyBalanceDeltas(deltas);
        }
    }
}
