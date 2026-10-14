package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.WireEnum;

public enum RoutingStrategy implements WireEnum {
    PRIORITY_WEIGHTED("priority_weighted"),
    LEAST_INFLIGHT("least_inflight"),
    LEAST_LATENCY("least_latency"),
    COST_FIRST("cost_first"),
    STICKY_CACHE("sticky_cache");

    private final String wireValue;

    RoutingStrategy(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
