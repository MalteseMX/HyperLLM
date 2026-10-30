package app.maltese.hyperllm.common.event;

public enum EventProducer {
    GATEWAY("gateway"),
    WORKER("worker"),
    ADMIN("admin"),
    CONSOLE("console");

    private final String wireValue;

    EventProducer(String wireValue) {
        this.wireValue = wireValue;
    }

    public String wireValue() {
        return wireValue;
    }
}
