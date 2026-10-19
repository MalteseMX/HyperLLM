package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.domain.billing.WalletBalance;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.gateway.auth.ApiKeyPrincipal;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.stereotype.Service;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;

import java.math.BigDecimal;

@Service
public class WalletAvailableStore {

    private final ReactiveStringRedisTemplate redis;
    private final WalletRepository wallets;
    private final RedisKeys keys;
    private final GatewayRuntimeProperties runtime;

    public WalletAvailableStore(
            ReactiveStringRedisTemplate redis,
            WalletRepository wallets,
            GatewayRuntimeProperties runtime
    ) {
        this.redis = redis;
        this.wallets = wallets;
        this.runtime = runtime;
        this.keys = RedisKeys.of(runtime.getRedisEnv());
    }

    public Mono<Void> ensure(ApiKeyPrincipal principal) {
        String key = keys.walletAvailable(principal.workspaceId());
        return redis.hasKey(key)
                .flatMap(exists -> exists ? Mono.empty() : load(principal, key));
    }

    private Mono<Void> load(ApiKeyPrincipal principal, String key) {
        return Mono.fromCallable(() -> wallets.findBalance(principal.walletId())
                        .map(WalletBalance::balance)
                        .orElse(BigDecimal.ZERO))
                .subscribeOn(Schedulers.boundedElastic())
                .flatMap(balance -> redis.opsForValue().set(
                                key,
                                Long.toString(MoneyUnits.toUnits(balance)),
                                runtime.getAvailableTtl())
                        .then());
    }
}
