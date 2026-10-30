package app.maltese.hyperllm.worker.billing;

import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

class WorkerBillingServiceTest {

    @Test
    @SuppressWarnings("unchecked")
    void aggregatesDebitsPerWalletInSingleBatch() {
        WalletRepository wallets = mock(WalletRepository.class);
        WorkerBillingService service = new WorkerBillingService(wallets);

        UUID walletA = UUID.randomUUID();
        UUID walletB = UUID.randomUUID();
        UUID workspaceId = UUID.randomUUID();
        UUID priceId = UUID.randomUUID();

        service.applyBatch(List.of(
                event(walletA, workspaceId, priceId, new BigDecimal("2.00000000")),
                event(walletA, workspaceId, priceId, new BigDecimal("0.50000000")),
                event(walletB, workspaceId, priceId, new BigDecimal("1.25000000")),
                event(walletB, workspaceId, priceId, BigDecimal.ZERO)));

        ArgumentCaptor<Map<UUID, BigDecimal>> captor = ArgumentCaptor.forClass(Map.class);
        verify(wallets).applyBalanceDeltas(captor.capture());
        Map<UUID, BigDecimal> deltas = captor.getValue();
        assertThat(deltas.get(walletA)).isEqualByComparingTo("-2.5");
        assertThat(deltas.get(walletB)).isEqualByComparingTo("-1.25");
    }

    @Test
    void skipsEmptyOrZeroBatches() {
        WalletRepository wallets = mock(WalletRepository.class);
        WorkerBillingService service = new WorkerBillingService(wallets);

        service.applyBatch(List.of());
        verifyNoInteractions(wallets);
    }

    private static BillingSettlementEvent event(
            UUID walletId,
            UUID workspaceId,
            UUID priceId,
            BigDecimal amount
    ) {
        return new BillingSettlementEvent(
                UUID.randomUUID(),
                walletId,
                workspaceId,
                priceId,
                100,
                50,
                0,
                0,
                "upstream",
                amount,
                amount,
                Instant.now());
    }
}
