package app.maltese.hyperllm.worker.billing;

import app.maltese.hyperllm.domain.billing.LedgerDirection;
import app.maltese.hyperllm.domain.billing.LedgerKind;
import app.maltese.hyperllm.domain.billing.WalletBalance;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import org.junit.jupiter.api.Test;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class WorkerBillingServiceTest {

    @Test
    void appliesRequestsAndAdjustmentsAndReturnsRedisDelta() {
        WalletRepository wallets = mock(WalletRepository.class);
        UUID walletId = UUID.randomUUID();
        UUID workspaceId = UUID.randomUUID();
        when(wallets.findBalance(walletId)).thenReturn(Optional.of(
                new WalletBalance(walletId, BigDecimal.ZERO, 0, 0, Instant.now())));
        when(wallets.applyLedgerDelta(walletId, 2L, new BigDecimal("3.00000000")))
                .thenReturn(true);

        WorkerBillingService service = new WorkerBillingService(wallets);
        Map<UUID, BigDecimal> adjustments = service.applyBatch(List.of(
                new LedgerEvent(1, walletId, workspaceId,
                        LedgerKind.REQUEST, LedgerDirection.DEBIT,
                        new BigDecimal("2.00000000")),
                new LedgerEvent(2, walletId, workspaceId,
                        LedgerKind.ADJUSTMENT, LedgerDirection.CREDIT,
                        new BigDecimal("5.00000000")),
                new LedgerEvent(2, walletId, workspaceId,
                        LedgerKind.ADJUSTMENT, LedgerDirection.CREDIT,
                        new BigDecimal("5.00000000"))));

        assertThat(adjustments).containsEntry(workspaceId, new BigDecimal("5.00000000"));
        verify(wallets).applyLedgerDelta(walletId, 2L, new BigDecimal("3.00000000"));
    }

    @Test
    void ignoresEntriesAlreadyApplied() {
        WalletRepository wallets = mock(WalletRepository.class);
        UUID walletId = UUID.randomUUID();
        UUID workspaceId = UUID.randomUUID();
        when(wallets.findBalance(walletId)).thenReturn(Optional.of(
                new WalletBalance(walletId, BigDecimal.TEN, 1, 5, Instant.now())));

        WorkerBillingService service = new WorkerBillingService(wallets);
        Map<UUID, BigDecimal> adjustments = service.applyBatch(List.of(
                new LedgerEvent(5, walletId, workspaceId,
                        LedgerKind.REQUEST, LedgerDirection.DEBIT,
                        new BigDecimal("2.00000000"))));

        assertThat(adjustments).isEmpty();
    }
}
