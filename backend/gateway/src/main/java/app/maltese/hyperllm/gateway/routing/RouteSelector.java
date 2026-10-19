package app.maltese.hyperllm.gateway.routing;

import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;
import app.maltese.hyperllm.protocol.capability.CapabilityRegistry;
import org.springframework.stereotype.Service;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ThreadLocalRandom;

@Service
public class RouteSelector {

    private final CapabilityRegistry capabilities;
    private final RouteHealth health;
    private final RouteConcurrency concurrency;

    public RouteSelector(
            CapabilityRegistry capabilities,
            RouteHealth health,
            RouteConcurrency concurrency
    ) {
        this.capabilities = capabilities;
        this.health = health;
        this.concurrency = concurrency;
    }

    public SelectedRoute select(
            GatewaySnapshot snapshot,
            String modelName,
            RequestFeatures features,
            Set<UUID> excludedRoutes
    ) {
        GatewaySnapshot.DownstreamModelView downstream = snapshot.downstreamModel(modelName)
                .filter(model -> model.status() == CatalogStatus.ACTIVE)
                .filter(model -> model.price() != null)
                .orElseThrow(() -> GatewayException.notFound("model not found: " + modelName));

        List<Candidate> candidates = candidates(snapshot, downstream, features, excludedRoutes);
        if (candidates.isEmpty()) {
            throw GatewayException.upstream("no route for model: " + modelName);
        }

        Map<Integer, List<Candidate>> byPriority = new LinkedHashMap<>();
        candidates.stream()
                .sorted(Comparator.comparingInt(candidate -> candidate.route().priority()))
                .forEach(candidate -> byPriority
                        .computeIfAbsent(candidate.route().priority(), ignored -> new ArrayList<>())
                        .add(candidate));

        for (List<Candidate> priorityCandidates : byPriority.values()) {
            List<Candidate> remaining = new ArrayList<>(priorityCandidates);
            while (!remaining.isEmpty()) {
                Candidate picked = pickWeighted(remaining);
                if (picked == null) {
                    break;
                }
                if (concurrency.tryAcquire(picked.route())) {
                    return new SelectedRoute(
                            downstream,
                            picked.route(),
                            picked.providerModel(),
                            picked.provider(),
                            downstream.price());
                }
                remaining.remove(picked);
            }
        }
        throw GatewayException.upstream("all routes are at capacity: " + modelName);
    }

    public void success(SelectedRoute selected) {
        health.success(selected.route().id());
    }

    public void failure(SelectedRoute selected) {
        health.failure(selected.route().id());
    }

    public void release(SelectedRoute selected) {
        concurrency.release(selected.route());
    }

    private List<Candidate> candidates(
            GatewaySnapshot snapshot,
            GatewaySnapshot.DownstreamModelView downstream,
            RequestFeatures features,
            Set<UUID> excludedRoutes
    ) {
        Set<UUID> excluded = excludedRoutes == null ? Set.of() : excludedRoutes;
        List<Candidate> candidates = new ArrayList<>();
        for (GatewaySnapshot.RouteView route : snapshot.routesFor(downstream.id())) {
            if (route.status() != CatalogStatus.ACTIVE
                    || route.weight() <= 0
                    || excluded.contains(route.id())
                    || !health.available(route.id())) {
                continue;
            }
            GatewaySnapshot.ProviderModelView providerModel = snapshot
                    .providerModel(route.providerModelId())
                    .filter(model -> model.status() == CatalogStatus.ACTIVE)
                    .orElse(null);
            GatewaySnapshot.ProviderView provider = providerModel == null
                    ? null
                    : snapshot.provider(providerModel.providerId())
                            .filter(candidate -> candidate.status() == CatalogStatus.ACTIVE)
                            .orElse(null);
            if (providerModel == null || provider == null) {
                continue;
            }
            if (!supports(features, providerModel)) {
                continue;
            }
            candidates.add(new Candidate(route, providerModel, provider));
        }
        return candidates;
    }

    private boolean supports(
            RequestFeatures features,
            GatewaySnapshot.ProviderModelView providerModel
    ) {
        return features.required().stream().allMatch(capability ->
                capabilities.supports(
                        app.maltese.hyperllm.gateway.error.Protocols.fromUpstream(
                                providerModel.protocol()),
                        capability));
    }

    private static Candidate pickWeighted(List<Candidate> candidates) {
        int total = candidates.stream().mapToInt(candidate -> candidate.route().weight()).sum();
        if (total <= 0) {
            return null;
        }
        int selected = ThreadLocalRandom.current().nextInt(total);
        for (Candidate candidate : candidates) {
            selected -= candidate.route().weight();
            if (selected < 0) {
                return candidate;
            }
        }
        return null;
    }

    private record Candidate(
            GatewaySnapshot.RouteView route,
            GatewaySnapshot.ProviderModelView providerModel,
            GatewaySnapshot.ProviderView provider
    ) {
    }
}
