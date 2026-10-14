package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum ProjectStatus implements WireEnum {
    ACTIVE("active"),
    ARCHIVED("archived");

    private final String wireValue;

    ProjectStatus(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
