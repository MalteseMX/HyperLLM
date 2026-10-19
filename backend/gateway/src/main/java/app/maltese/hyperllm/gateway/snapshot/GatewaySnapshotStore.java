package app.maltese.hyperllm.gateway.snapshot;

import jakarta.annotation.PostConstruct;
import org.springframework.stereotype.Component;

import java.util.concurrent.atomic.AtomicReference;

@Component
public class GatewaySnapshotStore {

    private final SnapshotSource source;
    private final AtomicReference<GatewaySnapshot> current = new AtomicReference<>();

    public GatewaySnapshotStore(SnapshotSource source) {
        this.source = source;
    }

    @PostConstruct
    public void load() {
        GatewaySnapshot snapshot = source.load();
        current.set(snapshot);
    }

    public GatewaySnapshot current() {
        GatewaySnapshot snapshot = current.get();
        if (snapshot == null) {
            throw new IllegalStateException("gateway snapshot is not loaded");
        }
        return snapshot;
    }
}
