package app.maltese.hyperllm.console.billing;

import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import org.springframework.stereotype.Service;

import java.math.BigDecimal;
import java.util.UUID;

@Service
public class WalletService {

    private final WalletRepository wallets;
    private final WorkspaceRepository workspaces;
    private final WalletRedisClient walletRedis;

    public WalletService(
            WalletRepository wallets,
            WorkspaceRepository workspaces,
            WalletRedisClient walletRedis
    ) {
        this.wallets = wallets;
        this.workspaces = workspaces;
        this.walletRedis = walletRedis;
    }

    public WalletDtos.WalletResponse get(UserPrincipal principal, UUID workspaceId) {
        requireMember(workspaceId, principal.id());
        Wallet wallet = loadWallet(workspaceId);
        BigDecimal balance = walletRedis.readAvailableBalance(workspaceId)
                .orElse(wallet.balance());
        return map(wallet, balance);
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
