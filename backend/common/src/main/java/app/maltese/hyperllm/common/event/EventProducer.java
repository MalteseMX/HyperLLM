package app.maltese.hyperllm.common.event;

public enum EventProducer {
    GATEWAY("gateway"),
    WORKER("worker"),
    ADMIN("admin"),
    CONSOLE("console"),
    DEBEZIUM("debezium");

    private final String wireValue;

    EventProducer(String wireValue) {
        this.wireValue = wireValue;
    }

    public String wireValue() {
        return wireValue;
    }
}
