package app.maltese.hyperllm.console.billing;

import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.domain.shared.Money;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.math.BigDecimal;
import java.util.Optional;
import java.util.UUID;

@Service
public class WalletRedisClient {

    private static final Logger log = LoggerFactory.getLogger(WalletRedisClient.class);

    private final StringRedisTemplate redis;
    private final RedisKeys keys;

    public WalletRedisClient(
            StringRedisTemplate redis,
            @Value("${hyperllm.redis.env:local}") String environment
    ) {
        this.redis = redis;
        this.keys = RedisKeys.of(environment);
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
}
