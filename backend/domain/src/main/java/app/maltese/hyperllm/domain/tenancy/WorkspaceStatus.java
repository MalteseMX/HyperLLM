package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum WorkspaceStatus implements WireEnum {
    ACTIVE("active"),
    SUSPENDED("suspended"),
    CLOSED("closed");

    private final String wireValue;

    WorkspaceStatus(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
