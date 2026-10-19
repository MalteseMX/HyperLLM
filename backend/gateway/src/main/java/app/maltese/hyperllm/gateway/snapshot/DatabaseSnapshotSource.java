package app.maltese.hyperllm.gateway.snapshot;

import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.billing.PriceVersionRepository;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.DownstreamModel;
import app.maltese.hyperllm.domain.catalog.ModelCatalogRepository;
import app.maltese.hyperllm.domain.catalog.ModelGroup;
import app.maltese.hyperllm.domain.catalog.Provider;
import app.maltese.hyperllm.domain.catalog.ProviderModel;
import app.maltese.hyperllm.domain.catalog.ProviderRepository;
import app.maltese.hyperllm.domain.catalog.Route;
import org.springframework.stereotype.Component;

import java.time.Instant;
import java.util.ArrayList;
import java.util.List;

/**
 * Builds the startup snapshot directly from PostgreSQL.
 */
@Component
public class DatabaseSnapshotSource implements SnapshotSource {

    private static final int MAX_ROWS = 10_000;

    private final ProviderRepository providers;
    private final ModelCatalogRepository catalog;
    private final PriceVersionRepository prices;

    public DatabaseSnapshotSource(
            ProviderRepository providers,
            ModelCatalogRepository catalog,
            PriceVersionRepository prices
    ) {
        this.providers = providers;
        this.catalog = catalog;
        this.prices = prices;
    }

    @Override
    public GatewaySnapshot load() {
        Instant now = Instant.now();

        List<GatewaySnapshot.ProviderView> providerViews = new ArrayList<>();
        List<GatewaySnapshot.ProviderModelView> providerModelViews = new ArrayList<>();
        for (Provider provider : providers.findAll(MAX_ROWS, 0)) {
            providerViews.add(new GatewaySnapshot.ProviderView(
                    provider.id(),
                    provider.name(),
                    provider.baseUrl(),
                    provider.credential(),
                    provider.status()));
            for (ProviderModel model : providers.listModels(provider.id())) {
                providerModelViews.add(new GatewaySnapshot.ProviderModelView(
                        model.id(),
                        model.providerId(),
                        model.upstreamModel(),
                        model.protocol(),
                        model.capabilities(),
                        model.status()));
            }
        }

        List<GatewaySnapshot.ModelGroupView> groupViews = new ArrayList<>();
        List<GatewaySnapshot.DownstreamModelView> downstreamViews = new ArrayList<>();
        List<GatewaySnapshot.RouteView> routeViews = new ArrayList<>();
        for (ModelGroup group : catalog.listGroups()) {
            groupViews.add(new GatewaySnapshot.ModelGroupView(
                    group.id(), group.name(), group.routingStrategy(), group.status()));
            for (DownstreamModel model : catalog.listDownstreamByGroup(group.id())) {
                PriceVersion price = prices.findEffective(
                                PriceScope.DOWNSTREAM, model.id(), now)
                        .orElse(null);
                downstreamViews.add(new GatewaySnapshot.DownstreamModelView(
                        model.id(),
                        model.modelGroupId(),
                        model.name(),
                        model.displayName(),
                        model.capabilities(),
                        model.status(),
                        price));
                for (Route route : catalog.listRoutes(model.id())) {
                    routeViews.add(new GatewaySnapshot.RouteView(
                            route.id(),
                            route.downstreamModelId(),
                            route.providerModelId(),
                            route.priority(),
                            route.weight(),
                            route.maxConcurrency(),
                            route.status()));
                }
            }
        }

        if (downstreamViews.isEmpty()) {
            throw new IllegalStateException("gateway snapshot has no downstream models");
        }
        return new GatewaySnapshot(
                providerViews, providerModelViews, groupViews, downstreamViews, routeViews);
    }
}
