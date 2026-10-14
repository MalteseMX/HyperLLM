package app.maltese.hyperllm.domain.account;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum AdminAccountStatus implements WireEnum {
    ACTIVE("active"),
    SUSPENDED("suspended"),
    CLOSED("closed");

    private final String wireValue;

    AdminAccountStatus(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
