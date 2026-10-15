package app.maltese.hyperllm.common.kafka;

/**
 * Consumer group naming shared by services.
 */
public final class KafkaConsumerGroups {

    private static final String PREFIX = "hyperllm.";

    private KafkaConsumerGroups() {
    }

    public static String forService(String service, String topic) {
        return PREFIX + segment(service, "service") + "." + segment(topic, "topic");
    }

    public static String worker(String topic) {
        return forService("worker", topic);
    }

    private static String segment(String value, String name) {
        if (value == null) {
            throw new IllegalArgumentException(name + " must not be null");
        }
        String trimmed = value.trim();
        if (trimmed.isEmpty()) {
            throw new IllegalArgumentException(name + " must not be blank");
        }
        if (trimmed.chars().anyMatch(Character::isWhitespace)) {
            throw new IllegalArgumentException(name + " must not contain whitespace");
        }
        return trimmed;
    }
}
