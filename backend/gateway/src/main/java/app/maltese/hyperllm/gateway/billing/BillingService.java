package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.domain.billing.CostCalculator;
import app.maltese.hyperllm.domain.billing.LedgerRepository;
import app.maltese.hyperllm.domain.billing.NewLedgerEntry;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.billing.UsageSource;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;
import app.maltese.hyperllm.gateway.auth.ApiKeyPrincipal;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.redis.HoldService;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import org.springframework.stereotype.Service;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;

import java.math.BigDecimal;
import java.util.UUID;

@Service
public class BillingService {

    private final BillingEstimator estimator;
    private final WalletAvailableStore available;
    private final HoldService holds;
    private final LedgerRepository ledger;
    private final GatewayRuntimeProperties runtime;

    public BillingService(
            BillingEstimator estimator,
            WalletAvailableStore available,
            HoldService holds,
            LedgerRepository ledger,
            GatewayRuntimeProperties runtime
    ) {
        this.estimator = estimator;
        this.available = available;
        this.holds = holds;
        this.ledger = ledger;
        this.runtime = runtime;
    }

    public Mono<Hold> reserve(
            ApiKeyPrincipal principal,
            UUID requestId,
            String requestBody,
            PriceVersion price
    ) {
        BillingEstimator.Estimate estimate = estimator.estimate(requestBody, price);
        long estimatedUnits = MoneyUnits.toUnits(estimate.cost().amount());
        long systemLimitUnits = MoneyUnits.toUnits(runtime.getSystemAdmissionLimit());

        return available.ensure(principal)
                .then(holds.reserve(
                        principal.workspaceId(),
                        requestId,
                        estimatedUnits,
                        systemLimitUnits,
                        runtime.getHoldTtl()))
                .flatMap(result -> {
                    if (result.success()) {
                        return Mono.just(new Hold(
                                requestId,
                                estimate.cost().amount(),
                                estimate.usage()));
                    }
                    if (result.code() == -2 || result.code() == -3) {
                        return Mono.error(GatewayException.insufficientBalance(
                                "insufficient wallet available balance"));
                    }
                    return Mono.error(GatewayException.of(
                            IrErrorType.OVERLOADED, "billing admission unavailable"));
                });
    }

    public Mono<Void> settle(
            ApiKeyPrincipal principal,
            UUID requestId,
            PriceVersion price,
            IrUsage upstreamUsage,
            String requestBody,
            BigDecimal heldAmount
    ) {
        boolean upstream = upstreamUsage != null
                && upstreamUsage.source()
                        == app.maltese.hyperllm.protocol.ir.UsageSource.UPSTREAM;
        TokenUsage usage = upstream
                ? new TokenUsage(
                        upstreamUsage.inputTokens(),
                        upstreamUsage.outputTokens(),
                        upstreamUsage.cacheReadTokens(),
                        upstreamUsage.cacheWriteTokens())
                : estimator.estimate(requestBody, price).usage();
        UsageSource source = upstream ? UsageSource.UPSTREAM : UsageSource.ESTIMATED;
        Money amount = CostCalculator.calculate(price, usage);

        NewLedgerEntry entry = new NewLedgerEntry(
                requestId,
                principal.walletId(),
                principal.workspaceId(),
                price.id(),
                app.maltese.hyperllm.domain.billing.LedgerKind.REQUEST,
                app.maltese.hyperllm.domain.billing.LedgerDirection.DEBIT,
                usage,
                source,
                heldAmount,
                amount.amount());

        return Mono.fromRunnable(() -> ledger.append(entry))
                .subscribeOn(Schedulers.boundedElastic())
                .then(holds.settle(
                        principal.workspaceId(),
                        requestId,
                        MoneyUnits.toUnits(amount.amount())));
    }

    public Mono<Void> release(ApiKeyPrincipal principal, UUID requestId) {
        return holds.release(principal.workspaceId(), requestId);
    }

    public record Hold(UUID requestId, BigDecimal amount, TokenUsage estimatedUsage) {
    }
}
