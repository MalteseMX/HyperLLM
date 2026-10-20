package app.maltese.hyperllm.worker.billing;

import app.maltese.hyperllm.domain.billing.LedgerDirection;
import app.maltese.hyperllm.domain.billing.LedgerKind;

import java.math.BigDecimal;
import java.util.UUID;

public record LedgerEvent(
        long seq,
        UUID walletId,
        UUID workspaceId,
        LedgerKind kind,
        LedgerDirection direction,
        BigDecimal amount
) {

    public BigDecimal signedAmount() {
        if (kind == LedgerKind.ADJUSTMENT && direction == LedgerDirection.CREDIT) {
            return amount;
        }
        return amount.negate();
    }

    public boolean adjustment() {
        return kind == LedgerKind.ADJUSTMENT;
    }
}
