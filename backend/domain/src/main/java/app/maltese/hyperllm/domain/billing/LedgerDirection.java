package app.maltese.hyperllm.domain.billing;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum LedgerDirection implements WireEnum {
    DEBIT("debit"),
    CREDIT("credit");

    private final String wireValue;

    LedgerDirection(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
