package app.maltese.hyperllm.gateway.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

import java.math.BigDecimal;
import java.time.Duration;

@ConfigurationProperties(prefix = "hyperllm.gateway")
public class GatewayRuntimeProperties {

    private String redisEnv = "local";
    private BigDecimal systemAdmissionLimit = BigDecimal.ZERO;
    private Duration holdTtl = Duration.ofHours(1);
    private Duration availableTtl = Duration.ofHours(24);
    private Duration authCacheTtl = Duration.ofMinutes(5);
    private Duration requestTimeout = Duration.ofSeconds(180);
    private int upstreamMaxConnections = 512;
    private Duration upstreamPendingAcquireTimeout = Duration.ofSeconds(10);
    private int maxUpstreamAttempts = 3;
    private String billingWalPath = System.getProperty("java.io.tmpdir") + "/hyperllm-gateway-billing.wal";
    private int billingWalMaxPending = 10_000;
    private Duration billingWalReplayInterval = Duration.ofSeconds(5);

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

    public int getUpstreamMaxConnections() {
        return upstreamMaxConnections;
    }

    public void setUpstreamMaxConnections(int upstreamMaxConnections) {
        this.upstreamMaxConnections = upstreamMaxConnections;
    }

    public Duration getUpstreamPendingAcquireTimeout() {
        return upstreamPendingAcquireTimeout;
    }

    public void setUpstreamPendingAcquireTimeout(Duration upstreamPendingAcquireTimeout) {
        this.upstreamPendingAcquireTimeout = upstreamPendingAcquireTimeout;
    }

    public int getMaxUpstreamAttempts() {
        return maxUpstreamAttempts;
    }

    public void setMaxUpstreamAttempts(int maxUpstreamAttempts) {
        this.maxUpstreamAttempts = maxUpstreamAttempts;
    }

    public String getBillingWalPath() {
        return billingWalPath;
    }

    public void setBillingWalPath(String billingWalPath) {
        this.billingWalPath = billingWalPath;
    }

    public int getBillingWalMaxPending() {
        return billingWalMaxPending;
    }

    public void setBillingWalMaxPending(int billingWalMaxPending) {
        this.billingWalMaxPending = billingWalMaxPending;
    }

    public Duration getBillingWalReplayInterval() {
        return billingWalReplayInterval;
    }

    public void setBillingWalReplayInterval(Duration billingWalReplayInterval) {
        this.billingWalReplayInterval = billingWalReplayInterval;
    }
}
