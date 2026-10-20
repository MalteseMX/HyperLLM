package app.maltese.hyperllm.worker.billing;

import app.maltese.hyperllm.common.redis.RedisKeys;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.math.BigDecimal;
import java.util.Map;
import java.util.UUID;

@Service
public class RedisWalletAdjuster {

    private final StringRedisTemplate redis;
    private final RedisKeys keys;

    public RedisWalletAdjuster(
            StringRedisTemplate redis,
            @Value("${hyperllm.redis.env:local}") String environment
    ) {
        this.redis = redis;
        this.keys = RedisKeys.of(environment);
    }

    public void adjust(Map<UUID, BigDecimal> adjustments) {
        adjustments.forEach((workspaceId, delta) -> {
            if (delta.signum() == 0) {
                return;
            }
            String key = keys.walletAvailable(workspaceId);
            if (Boolean.TRUE.equals(redis.hasKey(key))) {
                redis.opsForValue().increment(
                        key, delta.movePointRight(8).longValueExact());
            }
        });
    }
}
