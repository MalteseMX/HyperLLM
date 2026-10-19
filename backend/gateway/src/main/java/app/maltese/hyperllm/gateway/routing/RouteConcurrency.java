package app.maltese.hyperllm.gateway.routing;

import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;
import org.springframework.stereotype.Component;

import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicInteger;

@Component
public class RouteConcurrency {

    private final ConcurrentHashMap<UUID, AtomicInteger> inFlight = new ConcurrentHashMap<>();

    public boolean tryAcquire(GatewaySnapshot.RouteView route) {
        if (route.maxConcurrency() == null) {
            return true;
        }
        AtomicInteger counter = inFlight.computeIfAbsent(
                route.id(), ignored -> new AtomicInteger());
        while (true) {
            int current = counter.get();
            if (current >= route.maxConcurrency()) {
                return false;
            }
            if (counter.compareAndSet(current, current + 1)) {
                return true;
            }
        }
    }

    public void release(GatewaySnapshot.RouteView route) {
        if (route.maxConcurrency() == null) {
            return;
        }
        AtomicInteger counter = inFlight.get(route.id());
        if (counter != null) {
            counter.updateAndGet(value -> Math.max(0, value - 1));
        }
    }
}
