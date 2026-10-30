package app.maltese.hyperllm.common.event;

/**
 * Application-produced event types.
 */
public enum EventType {
    USAGE_RECORDED("usage.recorded"),
    BILLING_SETTLED("billing.settled"),
    CONFIG_SNAPSHOT_PUBLISHED("config.snapshot.published"),
    AUDIT_RECORDED("audit.recorded"),
    HEALTH_CHANGED("health.changed");

    private final String wireValue;

    EventType(String wireValue) {
        this.wireValue = wireValue;
    }

    public String wireValue() {
        return wireValue;
    }
}
