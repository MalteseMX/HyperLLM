package app.maltese.hyperllm.common.kafka;

import java.util.Set;

/**
 * v1 Kafka topics.
 */
public final class KafkaTopics {

    public static final String USAGE = "hyperllm.usage.v1";
    public static final String BILLING = "hyperllm.billing.v1";
    public static final String CONFIG = "hyperllm.config.v1";
    public static final String AUDIT = "hyperllm.audit.v1";
    public static final String HEALTH = "hyperllm.health.v1";

    public static final Set<String> ALL = Set.of(USAGE, BILLING, CONFIG, AUDIT, HEALTH);

    private KafkaTopics() {
    }
}
