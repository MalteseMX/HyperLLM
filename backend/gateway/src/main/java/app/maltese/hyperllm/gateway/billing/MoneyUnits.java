package app.maltese.hyperllm.gateway.billing;

import java.math.BigDecimal;

public final class MoneyUnits {

    public static final int SCALE = 8;

    private MoneyUnits() {
    }

    public static long toUnits(BigDecimal amount) {
        return amount.setScale(SCALE)
                .movePointRight(SCALE)
                .longValueExact();
    }

    public static BigDecimal fromUnits(long units) {
        return BigDecimal.valueOf(units, SCALE);
    }
}
