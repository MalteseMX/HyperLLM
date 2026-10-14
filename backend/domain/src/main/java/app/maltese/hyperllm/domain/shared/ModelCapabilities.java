package app.maltese.hyperllm.domain.shared;

/**
 * Protocol capability flags stored as an opaque JSON object.
 */
public record ModelCapabilities(JsonObject value) {

    public ModelCapabilities {
        DomainPreconditions.requireNonNull(value, "value");
    }

    public static ModelCapabilities empty() {
        return new ModelCapabilities(JsonObject.empty());
    }
}
