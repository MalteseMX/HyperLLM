package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum LedgerKind implements WireEnum {
    REQUEST("request"),
    ADJUSTMENT("adjustment");

    private final String wireValue;

    LedgerKind(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
