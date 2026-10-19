package app.maltese.hyperllm.gateway.snapshot;

import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.RoutingStrategy;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;

import java.net.URI;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

/**
 * Immutable configuration snapshot loaded once at gateway startup.
 */
public record GatewaySnapshot(
        List<ProviderView> providers,
        List<ProviderModelView> providerModels,
        List<ModelGroupView> modelGroups,
        List<DownstreamModelView> downstreamModels,
        List<RouteView> routes
) {

    public GatewaySnapshot {
        providers = List.copyOf(providers);
        providerModels = List.copyOf(providerModels);
        modelGroups = List.copyOf(modelGroups);
        downstreamModels = List.copyOf(downstreamModels);
        routes = List.copyOf(routes);
    }

    public Optional<ProviderView> provider(UUID id) {
        return providers.stream().filter(provider -> provider.id().equals(id)).findFirst();
    }

    public Optional<ProviderModelView> providerModel(UUID id) {
        return providerModels.stream().filter(model -> model.id().equals(id)).findFirst();
    }

    public Optional<ModelGroupView> modelGroup(UUID id) {
        return modelGroups.stream().filter(group -> group.id().equals(id)).findFirst();
    }

    public Optional<DownstreamModelView> downstreamModel(String name) {
        return downstreamModels.stream()
                .filter(model -> model.name().equals(name))
                .findFirst();
    }

    public List<RouteView> routesFor(UUID downstreamModelId) {
        return routes.stream()
                .filter(route -> route.downstreamModelId().equals(downstreamModelId))
                .toList();
    }

    public record ProviderView(
            UUID id,
            String name,
            URI baseUrl,
            EncryptedCredential credential,
            CatalogStatus status
    ) {
    }

    public record ProviderModelView(
            UUID id,
            UUID providerId,
            String upstreamModel,
            UpstreamProtocol protocol,
            ModelCapabilities capabilities,
            CatalogStatus status
    ) {
    }

    public record ModelGroupView(
            UUID id,
            String name,
            RoutingStrategy routingStrategy,
            CatalogStatus status
    ) {
    }

    public record DownstreamModelView(
            UUID id,
            UUID modelGroupId,
            String name,
            String displayName,
            ModelCapabilities capabilities,
            CatalogStatus status,
            PriceVersion price
    ) {
    }

    public record RouteView(
            UUID id,
            UUID downstreamModelId,
            UUID providerModelId,
            int priority,
            int weight,
            Integer maxConcurrency,
            CatalogStatus status
    ) {
    }
}
