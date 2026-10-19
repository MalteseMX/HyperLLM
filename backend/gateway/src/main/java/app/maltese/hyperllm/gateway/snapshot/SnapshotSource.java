package app.maltese.hyperllm.gateway.snapshot;

public interface SnapshotSource {

    GatewaySnapshot load();
}
