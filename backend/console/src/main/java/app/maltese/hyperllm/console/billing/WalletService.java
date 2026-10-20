package app.maltese.hyperllm.console.billing;

import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.billing.LedgerEntry;
import app.maltese.hyperllm.domain.billing.LedgerRepository;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletBalance;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import org.springframework.stereotype.Service;
import java.math.BigDecimal;
import java.util.List;
import java.util.UUID;

@Service
public class WalletService {

    private final WalletRepository wallets;
    private final LedgerRepository ledger;
    private final WorkspaceRepository workspaces;

    public WalletService(
            WalletRepository wallets,
            LedgerRepository ledger,
            WorkspaceRepository workspaces
    ) {
        this.wallets = wallets;
        this.ledger = ledger;
        this.workspaces = workspaces;
    }

    public WalletDtos.WalletResponse get(UserPrincipal principal, UUID workspaceId) {
        requireMember(workspaceId, principal.id());
        Wallet wallet = loadWallet(workspaceId);
        WalletBalance balance = wallets.findBalance(wallet.id()).orElse(null);
        return map(wallet, balance);
    }

    public WalletDtos.LedgerSliceResponse ledger(
            UserPrincipal principal,
            UUID workspaceId,
            Long afterSeq,
            Integer limit
    ) {
        requireMember(workspaceId, principal.id());
        Wallet wallet = loadWallet(workspaceId);
        int pageSize = limit == null ? PageRequest.DEFAULT_LIMIT : limit;
        try {
            new PageRequest(pageSize, 0);
        } catch (IllegalArgumentException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Invalid limit");
        }
        long after = afterSeq == null ? 0L : afterSeq;
        List<LedgerEntry> entries = ledger.findByWalletAfterSeq(wallet.id(), after, pageSize);
        List<WalletDtos.LedgerEntryResponse> items = entries.stream()
                .map(WalletService::map)
                .toList();
        Long next = entries.isEmpty() ? null : entries.get(entries.size() - 1).seq();
        return new WalletDtos.LedgerSliceResponse(items, next);
    }

    private Wallet loadWallet(UUID workspaceId) {
        return wallets.findByWorkspaceId(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "wallet not found"));
    }

    private void requireMember(UUID workspaceId, UUID userId) {
        workspaces.findById(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));
        workspaces.findMember(workspaceId, userId)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.FORBIDDEN, "workspace membership required"));
    }

    static WalletDtos.WalletResponse map(Wallet wallet, WalletBalance balance) {
        BigDecimal amount = balance == null ? BigDecimal.ZERO : balance.balance();
        return new WalletDtos.WalletResponse(
                wallet.id(),
                wallet.workspaceId(),
                wallet.currency().code(),
                wallet.status().wireValue(),
                amount.toPlainString(),
                balance == null ? 0L : balance.version(),
                balance == null ? 0L : balance.lastAppliedLedgerSeq(),
                wallet.createdAt(),
                wallet.updatedAt());
    }

    static WalletDtos.LedgerEntryResponse map(LedgerEntry entry) {
        return new WalletDtos.LedgerEntryResponse(
                entry.id(),
                entry.seq(),
                entry.requestId(),
                entry.walletId(),
                entry.workspaceId(),
                entry.priceVersionId(),
                entry.kind().wireValue(),
                entry.direction().wireValue(),
                new WalletDtos.UsageResponse(
                        entry.usage().inputTokens(),
                        entry.usage().outputTokens(),
                        entry.usage().cacheReadTokens(),
                        entry.usage().cacheWriteTokens()),
                entry.usageSource().wireValue(),
                entry.heldAmount().toPlainString(),
                entry.amount().toPlainString(),
                entry.createdAt());
    }
}
