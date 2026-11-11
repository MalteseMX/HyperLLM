package app.maltese.hyperllm.gateway.redis;

import app.maltese.hyperllm.domain.apikey.ApiKeyRepository;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.gateway.auth.ApiKeyAuthenticator;
import app.maltese.hyperllm.gateway.auth.CachedApiKey;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import org.junit.jupiter.api.Test;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.data.redis.core.script.RedisScript;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import tools.jackson.databind.ObjectMapper;

import java.time.Duration;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class RedisCallbackSchedulerTest {

    @Test
    @SuppressWarnings("unchecked")
    void holdServiceEmitsCallbacksOnParallelScheduler() {
        ReactiveStringRedisTemplate redis = mock(ReactiveStringRedisTemplate.class);
        when(redis.execute(any(RedisScript.class), anyList(), anyList()))
                .thenReturn(Flux.just(0L));

        HoldService holds = new HoldService(redis, new GatewayRuntimeProperties());
        AtomicReference<String> reserveThread = new AtomicReference<>();
        AtomicReference<String> settleThread = new AtomicReference<>();

        holds.reserve(UUID.randomUUID(), UUID.randomUUID(), 100L, 0L, Duration.ofMinutes(5))
                .doOnNext(ignored -> reserveThread.set(Thread.currentThread().getName()))
                .block();
        holds.settle(UUID.randomUUID(), UUID.randomUUID(), 50L)
                .doOnSuccess(ignored -> settleThread.set(Thread.currentThread().getName()))
                .block();

        assertThat(reserveThread.get()).startsWith("parallel-");
        assertThat(settleThread.get()).startsWith("parallel-");
    }

    @Test
    @SuppressWarnings("unchecked")
    void apiKeyAuthenticatorEmitsCachedHitOnParallelScheduler() throws Exception {
        ReactiveStringRedisTemplate redis = mock(ReactiveStringRedisTemplate.class);
        ReactiveValueOperations<String, String> valueOps = mock(ReactiveValueOperations.class);
        when(redis.opsForValue()).thenReturn(valueOps);

        ObjectMapper mapper = new ObjectMapper();
        CachedApiKey cached = new CachedApiKey(
                UUID.randomUUID(),
                UUID.randomUUID(),
                UUID.randomUUID(),
                UUID.randomUUID(),
                "USD",
                "active",
                null,
                false);
        when(valueOps.get(anyString())).thenReturn(Mono.just(mapper.writeValueAsString(cached)));

        ApiKeyAuthenticator authenticator = new ApiKeyAuthenticator(
                redis,
                mock(ApiKeyRepository.class),
                mock(WalletRepository.class),
                mock(WorkspaceRepository.class),
                mapper,
                new GatewayRuntimeProperties());

        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.post("/v1/messages")
                        .header("x-api-key", "sk-testkey0000000000000000000000000000000000000001")
                        .build());

        AtomicReference<String> authThread = new AtomicReference<>();
        authenticator.authenticate(exchange)
                .doOnNext(ignored -> authThread.set(Thread.currentThread().getName()))
                .block();

        assertThat(authThread.get()).startsWith("parallel-");
    }
}
