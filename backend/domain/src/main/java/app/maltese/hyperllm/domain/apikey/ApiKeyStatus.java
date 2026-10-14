package app.maltese.hyperllm.domain.apikey;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum ApiKeyStatus implements WireEnum {
    ACTIVE("active"),
    REVOKED("revoked");

    private final String wireValue;

    ApiKeyStatus(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
