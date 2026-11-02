package app.maltese.hyperllm.gateway.logging;

import app.maltese.hyperllm.common.event.RequestLogEvent;

/**
 * Publishes per-request metadata/latency/token/cost logs asynchronously.
 */
public interface RequestLogPublisher {

    void publish(RequestLogEvent event);
}
