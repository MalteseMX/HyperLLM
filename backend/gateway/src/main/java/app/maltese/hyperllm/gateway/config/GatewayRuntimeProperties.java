package app.maltese.hyperllm.gateway.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

import java.math.BigDecimal;
import java.time.Duration;

@ConfigurationProperties(prefix = "hyperllm.gateway")
public class GatewayRuntimeProperties {

    private String redisEnv = "local";
    private BigDecimal systemAdmissionLimit = BigDecimal.ZERO;
    private Duration holdTtl = Duration.ofHours(1);
    private Duration availableTtl = Duration.ofMinutes(10);
    private Duration authCacheTtl = Duration.ofMinutes(5);
    private Duration requestTimeout = Duration.ofSeconds(180);
    private int maxUpstreamAttempts = 3;

    public String getRedisEnv() {
        return redisEnv;
    }

    public void setRedisEnv(String redisEnv) {
        this.redisEnv = redisEnv;
    }

    public BigDecimal getSystemAdmissionLimit() {
        return systemAdmissionLimit;
    }

    public void setSystemAdmissionLimit(BigDecimal systemAdmissionLimit) {
        this.systemAdmissionLimit = systemAdmissionLimit;
    }

    public Duration getHoldTtl() {
        return holdTtl;
    }

    public void setHoldTtl(Duration holdTtl) {
        this.holdTtl = holdTtl;
    }

    public Duration getAvailableTtl() {
        return availableTtl;
    }

    public void setAvailableTtl(Duration availableTtl) {
        this.availableTtl = availableTtl;
    }

    public Duration getAuthCacheTtl() {
        return authCacheTtl;
    }

    public void setAuthCacheTtl(Duration authCacheTtl) {
        this.authCacheTtl = authCacheTtl;
    }

    public Duration getRequestTimeout() {
        return requestTimeout;
    }

    public void setRequestTimeout(Duration requestTimeout) {
        this.requestTimeout = requestTimeout;
    }

    public int getMaxUpstreamAttempts() {
        return maxUpstreamAttempts;
    }

    public void setMaxUpstreamAttempts(int maxUpstreamAttempts) {
        this.maxUpstreamAttempts = maxUpstreamAttempts;
    }
}
