package app.maltese.hyperllm.admin.billing;

import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.domain.shared.Money;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.core.io.ClassPathResource;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.RedisScript;
import org.springframework.stereotype.Service;
import org.springframework.util.StreamUtils;

import java.io.IOException;
import java.math.BigDecimal;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

@Service
public class WalletRedisClient {

    private static final Logger log = LoggerFactory.getLogger(WalletRedisClient.class);
    private static final int MAX_ATTEMPTS = 3;
    private static final long IDEMPOTENCY_TTL_SECONDS = 300L;

    private final StringRedisTemplate redis;
    private final RedisKeys keys;
    private final Duration availableTtl;
    private final RedisScript<Long> adjustScript;

    public WalletRedisClient(
            StringRedisTemplate redis,
            @Value("${hyperllm.redis.env:local}") String environment,
            @Value("${hyperllm.wallet.available-ttl:24h}") Duration availableTtl
    ) {
        this.redis = redis;
        this.keys = RedisKeys.of(environment);
        this.availableTtl = availableTtl;
        this.adjustScript = loadScript("redis/wallet_adjust.lua");
    }

    public Optional<BigDecimal> readAvailableBalance(UUID workspaceId) {
        try {
            String raw = redis.opsForValue().get(keys.walletAvailable(workspaceId));
            if (raw == null || raw.isBlank()) {
                return Optional.empty();
            }
            return Optional.of(BigDecimal.valueOf(Long.parseLong(raw), Money.SCALE));
        } catch (RuntimeException e) {
            log.warn("Failed to read realtime wallet balance from Redis for workspace {}: {}",
                    workspaceId, e.getMessage());
            return Optional.empty();
        }
    }

    /**
     * Atomically applies an idempotent relative delta to Redis if the wallet key exists.
     * Retries transient failures and throws SERVICE_UNAVAILABLE on persistent failure so
     * the caller's PostgreSQL transaction rolls back cleanly.
     */
    public void applyAdjustment(UUID workspaceId, UUID adjustmentId, BigDecimal delta) {
        long deltaUnits = delta.movePointRight(Money.SCALE).longValueExact();
        List<String> scriptKeys = List.of(
                keys.walletAvailable(workspaceId),
                keys.walletAdjustment(adjustmentId));
        RuntimeException lastError = null;
        for (int attempt = 1; attempt <= MAX_ATTEMPTS; attempt++) {
            try {
                redis.execute(
                        adjustScript,
                        scriptKeys,
                        Long.toString(deltaUnits),
                        Long.toString(availableTtl.toSeconds()),
                        Long.toString(IDEMPOTENCY_TTL_SECONDS));
                return;
            } catch (RuntimeException e) {
                lastError = e;
                log.warn("Redis wallet adjustment attempt {}/{} failed for workspace {} (adjustment {}): {}",
                        attempt, MAX_ATTEMPTS, workspaceId, adjustmentId, e.getMessage());
            }
        }
        throw new ApiException(
                ErrorCode.SERVICE_UNAVAILABLE,
                "Realtime wallet balance store unavailable; adjustment rolled back",
                lastError);
    }

    private static RedisScript<Long> loadScript(String path) {
        try {
            String body = StreamUtils.copyToString(
                    new ClassPathResource(path).getInputStream(),
                    StandardCharsets.UTF_8);
            return RedisScript.of(body, Long.class);
        } catch (IOException e) {
            throw new IllegalStateException("could not load redis script: " + path, e);
        }
    }
}
