package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum CatalogStatus implements WireEnum {
    ACTIVE("active"),
    DISABLED("disabled");

    private final String wireValue;

    CatalogStatus(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
