package app.maltese.hyperllm.domain.account;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum UserAccountStatus implements WireEnum {
    ACTIVE("active"),
    SUSPENDED("suspended"),
    CLOSED("closed");

    private final String wireValue;

    UserAccountStatus(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
