package app.maltese.hyperllm.gateway.routing;

import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;

public record SelectedRoute(
        GatewaySnapshot.DownstreamModelView downstream,
        GatewaySnapshot.RouteView route,
        GatewaySnapshot.ProviderModelView providerModel,
        GatewaySnapshot.ProviderView provider,
        PriceVersion price
) {
}
