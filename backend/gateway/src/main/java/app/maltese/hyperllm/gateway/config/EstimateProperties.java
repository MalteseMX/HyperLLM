package app.maltese.hyperllm.gateway.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

import java.math.BigDecimal;

@ConfigurationProperties(prefix = "hyperllm.estimate")
public class EstimateProperties {

    private int charsPerToken = 4;
    private BigDecimal cacheHitRate = new BigDecimal("0.95");
    private int outputTokens = 1000;

    public int getCharsPerToken() {
        return charsPerToken;
    }

    public void setCharsPerToken(int charsPerToken) {
        this.charsPerToken = charsPerToken;
    }

    public BigDecimal getCacheHitRate() {
        return cacheHitRate;
    }

    public void setCacheHitRate(BigDecimal cacheHitRate) {
        this.cacheHitRate = cacheHitRate;
    }

    public int getOutputTokens() {
        return outputTokens;
    }

    public void setOutputTokens(int outputTokens) {
        this.outputTokens = outputTokens;
    }
}
