package app.maltese.hyperllm.admin.billing;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.domain.billing.LedgerDirection;
import app.maltese.hyperllm.domain.billing.LedgerEntry;
import app.maltese.hyperllm.domain.billing.LedgerKind;
import app.maltese.hyperllm.domain.billing.NewLedgerEntry;
import app.maltese.hyperllm.domain.billing.LedgerRepository;
import app.maltese.hyperllm.domain.billing.NewWallet;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletBalance;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;
import app.maltese.hyperllm.domain.billing.UsageSource;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.math.BigDecimal;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class WalletService {

    private final WalletRepository wallets;
    private final LedgerRepository ledger;
    private final WorkspaceRepository workspaces;
    private final AuditService audit;

    public WalletService(
            WalletRepository wallets,
            LedgerRepository ledger,
            WorkspaceRepository workspaces,
            AuditService audit
    ) {
        this.wallets = wallets;
        this.ledger = ledger;
        this.workspaces = workspaces;
        this.audit = audit;
    }

    public WalletDtos.WalletResponse get(UUID workspaceId) {
        Wallet wallet = wallets.findByWorkspaceId(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "wallet not found"));
        WalletBalance balance = wallets.findBalance(wallet.id()).orElse(null);
        return map(wallet, balance);
    }

    @Transactional
    public WalletDtos.WalletResponse create(
            AdminPrincipal actor,
            UUID workspaceId,
            WalletDtos.CreateWalletRequest request
    ) {
        workspaces.findById(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));
        CurrencyCode currency;
        try {
            currency = CurrencyCode.of(request.currency());
        } catch (IllegalArgumentException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Invalid currency");
        }
        Wallet wallet = wallets.insert(new NewWallet(workspaceId, currency));
        WalletBalance balance = wallets.findBalance(wallet.id()).orElse(null);
        audit.record(
                actor,
                workspaceId,
                "create",
                "wallet",
                wallet.id().toString(),
                null,
                JsonObject.of(Map.of(
                        "id", wallet.id().toString(),
                        "workspaceId", workspaceId.toString(),
                        "currency", wallet.currency().code())));
        return map(wallet, balance);
    }

    @Transactional
    public WalletDtos.LedgerEntryResponse adjust(
            AdminPrincipal actor,
            UUID workspaceId,
            WalletDtos.AdjustWalletRequest request
    ) {
        Wallet wallet = wallets.findByWorkspaceId(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "wallet not found"));
        LedgerDirection direction = request.direction().equals("credit")
                ? LedgerDirection.CREDIT
                : LedgerDirection.DEBIT;
        BigDecimal amount;
        try {
            amount = Money.normalizeNonNegativeAmount(new BigDecimal(request.amount()));
        } catch (RuntimeException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Invalid adjustment amount");
        }
        if (amount.signum() == 0) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Adjustment amount must be positive");
        }

        LedgerEntry entry = ledger.append(new NewLedgerEntry(
                UUID.randomUUID(),
                wallet.id(),
                workspaceId,
                null,
                LedgerKind.ADJUSTMENT,
                direction,
                TokenUsage.empty(),
                UsageSource.ESTIMATED,
                BigDecimal.ZERO,
                amount));
        audit.record(
                actor,
                workspaceId,
                "adjust",
                "ledger",
                entry.id().toString(),
                null,
                JsonObject.of(Map.of(
                        "id", entry.id().toString(),
                        "walletId", entry.walletId().toString(),
                        "direction", entry.direction().wireValue(),
                        "amount", entry.amount().toPlainString())));
        return map(entry);
    }

    public WalletDtos.LedgerSliceResponse ledger(UUID workspaceId, Long afterSeq, Integer limit) {
        Wallet wallet = wallets.findByWorkspaceId(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "wallet not found"));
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
