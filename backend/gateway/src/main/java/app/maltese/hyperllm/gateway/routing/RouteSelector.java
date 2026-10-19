package app.maltese.hyperllm.gateway.routing;

import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;
import org.springframework.stereotype.Service;

import java.util.Comparator;

@Service
public class RouteSelector {

    public SelectedRoute select(GatewaySnapshot snapshot, String modelName) {
        GatewaySnapshot.DownstreamModelView downstream = snapshot.downstreamModel(modelName)
                .filter(model -> model.status() == CatalogStatus.ACTIVE)
                .filter(model -> model.price() != null)
                .orElseThrow(() -> GatewayException.notFound("model not found: " + modelName));

        GatewaySnapshot.RouteView route = snapshot.routesFor(downstream.id()).stream()
                .filter(candidate -> candidate.status() == CatalogStatus.ACTIVE)
                .filter(candidate -> candidate.weight() > 0)
                .sorted(Comparator.comparingInt(GatewaySnapshot.RouteView::priority)
                        .thenComparing(Comparator.comparingInt(
                                GatewaySnapshot.RouteView::weight).reversed()))
                .findFirst()
                .orElseThrow(() -> GatewayException.upstream("no route for model: " + modelName));

        GatewaySnapshot.ProviderModelView providerModel = snapshot
                .providerModel(route.providerModelId())
                .filter(model -> model.status() == CatalogStatus.ACTIVE)
                .orElseThrow(() -> GatewayException.upstream("provider model is unavailable"));

        GatewaySnapshot.ProviderView provider = snapshot
                .provider(providerModel.providerId())
                .filter(candidate -> candidate.status() == CatalogStatus.ACTIVE)
                .orElseThrow(() -> GatewayException.upstream("provider is unavailable"));

        return new SelectedRoute(downstream, route, providerModel, provider, downstream.price());
    }
}
