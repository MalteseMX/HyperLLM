package app.maltese.hyperllm.gateway.auth;

import app.maltese.hyperllm.common.crypto.ApiKeyGenerator;
import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.domain.apikey.ApiKey;
import app.maltese.hyperllm.domain.apikey.ApiKeyRepository;
import app.maltese.hyperllm.domain.apikey.ApiKeyStatus;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.tenancy.Workspace;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;
import tools.jackson.databind.ObjectMapper;

import java.time.Duration;
import java.time.Instant;

@Service
public class ApiKeyAuthenticator {

    private final ReactiveStringRedisTemplate redis;
    private final ApiKeyRepository apiKeys;
    private final WalletRepository wallets;
    private final WorkspaceRepository workspaces;
    private final ObjectMapper objectMapper;
    private final RedisKeys keys;
    private final Duration cacheTtl;

    public ApiKeyAuthenticator(
            ReactiveStringRedisTemplate redis,
            ApiKeyRepository apiKeys,
            WalletRepository wallets,
            WorkspaceRepository workspaces,
            ObjectMapper objectMapper,
            GatewayRuntimeProperties runtime
    ) {
        this.redis = redis;
        this.apiKeys = apiKeys;
        this.wallets = wallets;
        this.workspaces = workspaces;
        this.objectMapper = objectMapper;
        this.keys = RedisKeys.of(runtime.getRedisEnv());
        this.cacheTtl = runtime.getAuthCacheTtl();
    }

    public Mono<ApiKeyPrincipal> authenticate(ServerWebExchange exchange) {
        String plaintext = ApiKeyExtractor.extract(exchange);
        if (plaintext == null || !plaintext.startsWith("sk-")) {
            return Mono.error(GatewayException.unauthenticated("missing api key"));
        }

        String hash = ApiKeyGenerator.hash(plaintext);
        String key = keys.authKey(hash);
        return redis.opsForValue().get(key)
                .publishOn(Schedulers.parallel())
                .flatMap(json -> parse(json))
                .switchIfEmpty(Mono.defer(() -> loadFromDatabase(hash, key)))
                .flatMap(entry -> validate(entry))
                .onErrorMap(
                        error -> !(error instanceof GatewayException)
                                && !(error instanceof IllegalArgumentException),
                        error -> GatewayException.of(
                                IrErrorType.OVERLOADED, "authentication cache unavailable"));
    }

    private Mono<CachedApiKey> loadFromDatabase(String hash, String cacheKey) {
        return Mono.fromCallable(() -> {
                    ApiKey apiKey = apiKeys.findByKeyHash(hash)
                            .orElseThrow(() -> GatewayException.unauthenticated(
                                    "invalid api key"));
                    Wallet wallet = wallets.findByWorkspaceId(apiKey.workspaceId())
                            .orElseThrow(() -> GatewayException.unauthenticated(
                                    "workspace wallet not found"));
                    Workspace workspace = workspaces.findById(apiKey.workspaceId())
                            .orElseThrow(() -> GatewayException.unauthenticated(
                                    "workspace not found"));
                    return new CachedApiKey(
                            apiKey.id(),
                            apiKey.workspaceId(),
                            apiKey.projectId(),
                            wallet.id(),
                            wallet.currency().code(),
                            apiKey.status().wireValue(),
                            apiKey.expiresAt(),
                            workspace.zdrEnabled());
                })
                .subscribeOn(Schedulers.boundedElastic())
                .flatMap(entry -> redis.opsForValue()
                        .set(cacheKey, write(entry), cacheTtl)
                        .thenReturn(entry)
                        .publishOn(Schedulers.parallel()));
    }

    private Mono<CachedApiKey> parse(String json) {
        try {
            return Mono.just(objectMapper.readValue(json, CachedApiKey.class));
        } catch (RuntimeException e) {
            return Mono.empty();
        }
    }

    private Mono<ApiKeyPrincipal> validate(CachedApiKey entry) {
        if (!ApiKeyStatus.ACTIVE.wireValue().equals(entry.status())) {
            return Mono.error(GatewayException.unauthenticated("api key is not active"));
        }
        if (entry.expiresAt() != null && !entry.expiresAt().isAfter(Instant.now())) {
            return Mono.error(GatewayException.unauthenticated("api key has expired"));
        }
        return Mono.just(new ApiKeyPrincipal(
                entry.apiKeyId(),
                entry.workspaceId(),
                entry.projectId(),
                entry.walletId(),
                CurrencyCode.of(entry.currency()),
                entry.zdrEnabled()));
    }

    private String write(CachedApiKey entry) {
        try {
            return objectMapper.writeValueAsString(entry);
        } catch (RuntimeException e) {
            throw GatewayException.internal("could not serialize api key cache entry");
        }
    }
}
