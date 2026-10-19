package app.maltese.hyperllm.gateway.routing;

import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.RoutingStrategy;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;
import app.maltese.hyperllm.protocol.capability.Capability;
import app.maltese.hyperllm.protocol.capability.CapabilityRegistry;
import org.junit.jupiter.api.Test;

import java.net.URI;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

class RouteSelectorTest {

    private static final UUID PROVIDER_ID = UUID.randomUUID();
    private static final UUID CHAT_MODEL_ID = UUID.randomUUID();
    private static final UUID ANTHROPIC_MODEL_ID = UUID.randomUUID();
    private static final UUID GROUP_ID = UUID.randomUUID();
    private static final UUID DOWNSTREAM_ID = UUID.randomUUID();
    private static final UUID CHAT_ROUTE_ID = UUID.randomUUID();
    private static final UUID ANTHROPIC_ROUTE_ID = UUID.randomUUID();

    private final RouteSelector selector = new RouteSelector(
            CapabilityRegistry.defaults(), new RouteHealth(), new RouteConcurrency());

    @Test
    void prefersHigherPriorityRouteWhenCapabilitiesMatch() {
        SelectedRoute selected = selector.select(
                snapshot(), "smart-chat",
                new RequestFeatures(Set.of(Capability.TEXT)), Set.of());

        assertThat(selected.route().id()).isEqualTo(CHAT_ROUTE_ID);
    }

    @Test
    void skipsProtocolsWithoutThinking() {
        SelectedRoute selected = selector.select(
                snapshot(), "smart-chat",
                new RequestFeatures(Set.of(Capability.TEXT, Capability.THINKING)), Set.of());

        assertThat(selected.route().id()).isEqualTo(ANTHROPIC_ROUTE_ID);
    }

    @Test
    void skipsProtocolsWithoutFileSupport() {
        SelectedRoute selected = selector.select(
                snapshot(), "smart-chat",
                new RequestFeatures(Set.of(Capability.TEXT, Capability.FILE)), Set.of());

        assertThat(selected.route().id()).isEqualTo(ANTHROPIC_ROUTE_ID);
    }

    private static GatewaySnapshot snapshot() {
        Instant now = Instant.now();
        CurrencyCode usd = CurrencyCode.of("USD");
        PriceVersion price = new PriceVersion(
                UUID.randomUUID(), PriceScope.DOWNSTREAM, DOWNSTREAM_ID, null, usd,
                Money.of("1", "USD"), Money.of("2", "USD"),
                Money.of("0.1", "USD"), Money.of("0.2", "USD"),
                now, now);
        return new GatewaySnapshot(
                List.of(new GatewaySnapshot.ProviderView(
                        PROVIDER_ID, "mock", URI.create("https://example.com"),
                        null, CatalogStatus.ACTIVE)),
                List.of(
                        new GatewaySnapshot.ProviderModelView(
                                CHAT_MODEL_ID, PROVIDER_ID, "chat", UpstreamProtocol.OPENAI_CHAT,
                                ModelCapabilities.empty(), CatalogStatus.ACTIVE),
                        new GatewaySnapshot.ProviderModelView(
                                ANTHROPIC_MODEL_ID, PROVIDER_ID, "anthropic",
                                UpstreamProtocol.ANTHROPIC_MESSAGES,
                                ModelCapabilities.empty(), CatalogStatus.ACTIVE)),
                List.of(new GatewaySnapshot.ModelGroupView(
                        GROUP_ID, "smart", RoutingStrategy.PRIORITY_WEIGHTED,
                        CatalogStatus.ACTIVE)),
                List.of(new GatewaySnapshot.DownstreamModelView(
                        DOWNSTREAM_ID, GROUP_ID, "smart-chat", "Smart",
                        ModelCapabilities.empty(), CatalogStatus.ACTIVE, price)),
                List.of(
                        new GatewaySnapshot.RouteView(
                                CHAT_ROUTE_ID, DOWNSTREAM_ID, CHAT_MODEL_ID,
                                0, 100, null, CatalogStatus.ACTIVE),
                        new GatewaySnapshot.RouteView(
                                ANTHROPIC_ROUTE_ID, DOWNSTREAM_ID, ANTHROPIC_MODEL_ID,
                                1, 100, null, CatalogStatus.ACTIVE)));
    }
}
