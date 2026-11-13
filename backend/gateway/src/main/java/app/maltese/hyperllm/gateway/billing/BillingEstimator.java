package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.domain.billing.CostCalculator;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;
import app.maltese.hyperllm.gateway.config.EstimateProperties;
import org.springframework.stereotype.Service;

import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.nio.ByteOrder;

@Service
public class BillingEstimator {

    private static final VarHandle LONG_ARRAY_VIEW =
            MethodHandles.byteArrayViewVarHandle(long[].class, ByteOrder.nativeOrder());
    private static final long HIGH_BITS = 0x8080808080808080L;

    private final EstimateProperties properties;

    public BillingEstimator(EstimateProperties properties) {
        this.properties = properties;
    }

    public Estimate estimate(String requestBody, PriceVersion price) {
        int characters = requestBody == null
                ? 0
                : requestBody.codePointCount(0, requestBody.length());
        return estimateFromCharacters(characters, price);
    }

    public Estimate estimate(byte[] utf8RequestBody, PriceVersion price) {
        int characters = utf8CodePointCount(utf8RequestBody);
        return estimateFromCharacters(characters, price);
    }

    private Estimate estimateFromCharacters(int characters, PriceVersion price) {
        int estimatedInput = characters == 0
                ? 1
                : Math.max(1, (int) Math.ceil(
                        (double) characters / properties.getCharsPerToken()));
        int cacheRead = BigDecimal.valueOf(estimatedInput)
                .multiply(properties.getCacheHitRate())
                .setScale(0, RoundingMode.HALF_UP)
                .intValueExact();
        cacheRead = Math.min(cacheRead, estimatedInput);
        int netInput = estimatedInput - cacheRead;
        int output = properties.getOutputTokens();

        TokenUsage usage = new TokenUsage(netInput, output, cacheRead, 0);
        Money cost = CostCalculator.calculate(price, usage);
        return new Estimate(usage, cost);
    }

    static int utf8CodePointCount(byte[] bytes) {
        if (bytes == null || bytes.length == 0) {
            return 0;
        }
        int len = bytes.length;
        int continuations = 0;
        int i = 0;
        int limit = len & ~7;
        for (; i < limit; i += 8) {
            long w = (long) LONG_ARRAY_VIEW.get(bytes, i);
            continuations += Long.bitCount(w & (~w << 1) & HIGH_BITS);
        }
        for (; i < len; i++) {
            if ((bytes[i] & 0xC0) == 0x80) {
                continuations++;
            }
        }
        return len - continuations;
    }

    public record Estimate(TokenUsage usage, Money cost) {
    }
}
