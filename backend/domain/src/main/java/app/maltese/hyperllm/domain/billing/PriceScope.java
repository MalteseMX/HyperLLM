package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.WireEnum;

/**
 * Matches the price_version.scope database check.
 */
public enum PriceScope implements WireEnum {
    DOWNSTREAM("downstream"),
    PROVIDER("provider");

    private final String wireValue;

    PriceScope(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
