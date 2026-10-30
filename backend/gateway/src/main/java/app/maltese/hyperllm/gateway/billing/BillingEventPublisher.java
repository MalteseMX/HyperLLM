package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.common.event.BillingSettlementEvent;

/**
 * Publishes billing settlement events to Kafka (with local WAL fallback on failure).
 */
public interface BillingEventPublisher {

    void publish(BillingSettlementEvent event);

    /**
     * Returns true when durable fallback backlog exceeds the configured threshold
     * and new requests should be shed to prevent unbounded unbilled traffic.
     */
    boolean isBackpressured();
}
