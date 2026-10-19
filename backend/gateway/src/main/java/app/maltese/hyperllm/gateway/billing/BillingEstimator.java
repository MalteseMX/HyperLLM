package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.domain.billing.CostCalculator;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;
import app.maltese.hyperllm.gateway.config.EstimateProperties;
import org.springframework.stereotype.Service;

import java.math.BigDecimal;
import java.math.RoundingMode;

@Service
public class BillingEstimator {

    private final EstimateProperties properties;

    public BillingEstimator(EstimateProperties properties) {
        this.properties = properties;
    }

    public Estimate estimate(String requestBody, PriceVersion price) {
        int characters = requestBody == null
                ? 0
                : requestBody.codePointCount(0, requestBody.length());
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

    public record Estimate(TokenUsage usage, Money cost) {
    }
}
