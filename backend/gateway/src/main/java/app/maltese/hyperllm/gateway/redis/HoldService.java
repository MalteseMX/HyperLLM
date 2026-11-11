package app.maltese.hyperllm.gateway.redis;

import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import org.springframework.core.io.ClassPathResource;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.script.RedisScript;
import org.springframework.stereotype.Service;
import org.springframework.util.StreamUtils;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import java.util.UUID;

@Service
public class HoldService {

    private final ReactiveStringRedisTemplate redis;
    private final RedisKeys keys;
    private final Duration availableTtl;
    private final RedisScript<Long> reserve;
    private final RedisScript<Long> settle;
    private final RedisScript<Long> release;

    public HoldService(
            ReactiveStringRedisTemplate redis,
            GatewayRuntimeProperties runtime
    ) {
        this.redis = redis;
        this.keys = RedisKeys.of(runtime.getRedisEnv());
        this.availableTtl = runtime.getAvailableTtl();
        this.reserve = script("hold_reserve.lua");
        this.settle = script("hold_settle.lua");
        this.release = script("hold_release.lua");
    }

    public Mono<ReserveResult> reserve(
            UUID workspaceId,
            UUID requestId,
            long estimatedUnits,
            long systemLimitUnits,
            Duration ttl
    ) {
        return redis.execute(
                        reserve,
                        List.of(keys.walletAvailable(workspaceId), keys.hold(requestId)),
                        List.of(
                                Long.toString(estimatedUnits),
                                Long.toString(systemLimitUnits),
                                Long.toString(ttl.toSeconds()),
                                Long.toString(availableTtl.toSeconds())))
                .next()
                .defaultIfEmpty(-1L)
                .publishOn(Schedulers.parallel())
                .map(ReserveResult::new)
                .onErrorMap(error -> GatewayException.of(
                        IrErrorType.OVERLOADED, "billing store unavailable"));
    }

    public Mono<Void> settle(UUID workspaceId, UUID requestId, long actualUnits) {
        return redis.execute(
                        settle,
                        List.of(keys.walletAvailable(workspaceId), keys.hold(requestId)),
                        List.of(
                                Long.toString(actualUnits),
                                Long.toString(availableTtl.toSeconds())))
                .next()
                .defaultIfEmpty(0L)
                .then()
                .publishOn(Schedulers.parallel())
                .onErrorMap(error -> GatewayException.of(
                        IrErrorType.OVERLOADED, "could not settle hold"));
    }

    public Mono<Void> release(UUID workspaceId, UUID requestId) {
        return redis.execute(
                        release,
                        List.of(keys.walletAvailable(workspaceId), keys.hold(requestId)),
                        List.of(Long.toString(availableTtl.toSeconds())))
                .next()
                .defaultIfEmpty(0L)
                .then()
                .publishOn(Schedulers.parallel())
                .onErrorMap(error -> GatewayException.of(
                        IrErrorType.OVERLOADED, "could not release hold"));
    }

    private static RedisScript<Long> script(String name) {
        try {
            String body = StreamUtils.copyToString(
                    new ClassPathResource("redis/" + name).getInputStream(),
                    StandardCharsets.UTF_8);
            return RedisScript.of(body, Long.class);
        } catch (IOException e) {
            throw new IllegalStateException("could not load redis script: " + name, e);
        }
    }

    public record ReserveResult(long code) {

        public boolean success() {
            return code == 0;
        }
    }
}
