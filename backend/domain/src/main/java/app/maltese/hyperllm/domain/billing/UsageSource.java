package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.WireEnum;

/**
 * Matches the ledger.usage_source database check.
 */
public enum UsageSource implements WireEnum {
    UPSTREAM("upstream"),
    ESTIMATED("estimated");

    private final String wireValue;

    UsageSource(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
