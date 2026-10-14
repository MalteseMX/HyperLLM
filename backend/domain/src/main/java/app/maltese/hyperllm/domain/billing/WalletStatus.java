package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum WalletStatus implements WireEnum {
    ACTIVE("active"),
    FROZEN("frozen"),
    CLOSED("closed");

    private final String wireValue;

    WalletStatus(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
