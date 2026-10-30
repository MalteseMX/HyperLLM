package app.maltese.hyperllm.admin.billing;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.domain.billing.NewWallet;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.math.BigDecimal;
import java.util.Map;
import java.util.UUID;

@Service
public class WalletService {

    private final WalletRepository wallets;
    private final WorkspaceRepository workspaces;
    private final WalletRedisClient walletRedis;
    private final AuditService audit;

    public WalletService(
            WalletRepository wallets,
            WorkspaceRepository workspaces,
            WalletRedisClient walletRedis,
            AuditService audit
    ) {
        this.wallets = wallets;
        this.workspaces = workspaces;
        this.walletRedis = walletRedis;
        this.audit = audit;
    }

    public WalletDtos.WalletResponse get(UUID workspaceId) {
        Wallet wallet = wallets.findByWorkspaceId(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "wallet not found"));
        BigDecimal balance = walletRedis.readAvailableBalance(workspaceId)
                .orElse(wallet.balance());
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
        return map(wallet, wallet.balance());
    }

    @Transactional
    public WalletDtos.WalletResponse adjust(
            AdminPrincipal actor,
            UUID workspaceId,
            WalletDtos.AdjustWalletRequest request
    ) {
        Wallet wallet = wallets.findByWorkspaceId(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "wallet not found"));
        boolean credit = request.direction().equals("credit");
        BigDecimal amount;
        try {
            amount = Money.normalizeNonNegativeAmount(new BigDecimal(request.amount()));
        } catch (RuntimeException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Invalid adjustment amount");
        }
        if (amount.signum() == 0) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Adjustment amount must be positive");
        }

        BigDecimal delta = credit ? amount : amount.negate();
        Wallet updated = wallets.applyBalanceDelta(wallet.id(), delta)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "wallet not found"));

        UUID adjustmentId = UUID.randomUUID();
        audit.record(
                actor,
                workspaceId,
                "adjust",
                "wallet",
                updated.id().toString(),
                JsonObject.of(Map.of("balance", wallet.balance().toPlainString())),
                JsonObject.of(Map.of(
                        "adjustmentId", adjustmentId.toString(),
                        "walletId", updated.id().toString(),
                        "direction", request.direction(),
                        "amount", amount.toPlainString(),
                        "balance", updated.balance().toPlainString())));

        // Apply idempotent relative delta to Redis before committing PG transaction;
        // if Redis is unavailable, throw 503 to roll back PG and keep both stores consistent.
        walletRedis.applyAdjustment(workspaceId, adjustmentId, delta);

        BigDecimal realtimeBalance = walletRedis.readAvailableBalance(workspaceId)
                .orElse(updated.balance());
        return map(updated, realtimeBalance);
    }

    static WalletDtos.WalletResponse map(Wallet wallet, BigDecimal displayBalance) {
        BigDecimal amount = Money.normalizeAmount(displayBalance);
        return new WalletDtos.WalletResponse(
                wallet.id(),
                wallet.workspaceId(),
                wallet.currency().code(),
                wallet.status().wireValue(),
                amount.toPlainString(),
                wallet.version(),
                wallet.createdAt(),
                wallet.updatedAt());
    }
}
