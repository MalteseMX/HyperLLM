package app.maltese.hyperllm.gateway.routing;

import org.springframework.stereotype.Component;

import java.time.Duration;
import java.time.Instant;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;

@Component
public class RouteHealth {

    private static final int FAILURE_THRESHOLD = 3;
    private static final Duration OPEN_DURATION = Duration.ofSeconds(30);

    private final ConcurrentHashMap<UUID, State> states = new ConcurrentHashMap<>();

    public boolean available(UUID routeId) {
        State state = states.get(routeId);
        return state == null || state.openUntil() == null
                || !Instant.now().isBefore(state.openUntil());
    }

    public void success(UUID routeId) {
        states.remove(routeId);
    }

    public void failure(UUID routeId) {
        states.compute(routeId, (ignored, state) -> {
            int failures = state == null ? 1 : state.failures() + 1;
            Instant openUntil = failures >= FAILURE_THRESHOLD
                    ? Instant.now().plus(OPEN_DURATION)
                    : null;
            return new State(failures, openUntil);
        });
    }

    public record State(int failures, Instant openUntil) {
    }
}
