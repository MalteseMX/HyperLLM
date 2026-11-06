package app.maltese.hyperllm.common.archive;

public enum RetentionTier {
    STANDARD("standard", "standard/", 90),
    ZDR("zdr", "zdr/", 7),
    ZDR_FLAGGED("zdr_flagged", "zdr-flagged/", 30);

    private final String wireValue;
    private final String keyPrefix;
    private final int retentionDays;

    RetentionTier(String wireValue, String keyPrefix, int retentionDays) {
        this.wireValue = wireValue;
        this.keyPrefix = keyPrefix;
        this.retentionDays = retentionDays;
    }

    public String wireValue() {
        return wireValue;
    }

    public String keyPrefix() {
        return keyPrefix;
    }

    public int retentionDays() {
        return retentionDays;
    }

    public static RetentionTier resolve(boolean zdr, boolean riskFlagged) {
        if (!zdr) {
            return STANDARD;
        }
        return riskFlagged ? ZDR_FLAGGED : ZDR;
    }

    public static RetentionTier fromWire(String wire) {
        if (wire == null || wire.isBlank()) {
            return STANDARD;
        }
        for (RetentionTier tier : values()) {
            if (tier.wireValue.equals(wire)) {
                return tier;
            }
        }
        throw new IllegalArgumentException("unknown retention tier: " + wire);
    }
}
