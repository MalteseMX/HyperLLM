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
import app.maltese.hyperllm.domain.catalog.RoutingStrategy;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.domain.shared.Money;
import org.junit.jupiter.api.Test;

import java.net.URI;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class DatabaseSnapshotSourceTest {

    @Test
    void buildsSnapshotFromRepositories() {
        ProviderRepository providers = mock(ProviderRepository.class);
        ModelCatalogRepository catalog = mock(ModelCatalogRepository.class);
        PriceVersionRepository prices = mock(PriceVersionRepository.class);

        UUID providerId = UUID.randomUUID();
        UUID providerModelId = UUID.randomUUID();
        UUID groupId = UUID.randomUUID();
        UUID downstreamId = UUID.randomUUID();
        UUID routeId = UUID.randomUUID();
        Provider provider = new Provider(
                providerId, "openai", URI.create("https://api.openai.com"),
                null, CatalogStatus.ACTIVE, Instant.now(), Instant.now());
        ProviderModel providerModel = new ProviderModel(
                providerModelId, providerId, "gpt-5", UpstreamProtocol.OPENAI_CHAT,
                ModelCapabilities.empty(), CatalogStatus.ACTIVE, Instant.now(), Instant.now());
        ModelGroup group = new ModelGroup(
                groupId, "smart", null, RoutingStrategy.PRIORITY_WEIGHTED,
                CatalogStatus.ACTIVE, Instant.now(), Instant.now());
        DownstreamModel downstream = new DownstreamModel(
                downstreamId, groupId, "smart-chat", "Smart Chat",
                ModelCapabilities.empty(), CatalogStatus.ACTIVE, Instant.now(), Instant.now());
        Route route = new Route(
                routeId, downstreamId, providerModelId, 0, 100, null,
                CatalogStatus.ACTIVE, Instant.now(), Instant.now());
        CurrencyCode usd = CurrencyCode.of("USD");
        PriceVersion price = new PriceVersion(
                UUID.randomUUID(), PriceScope.DOWNSTREAM, downstreamId, null, usd,
                Money.of("1", "USD"), Money.of("2", "USD"),
                Money.of("0.1", "USD"), Money.of("0.2", "USD"),
                Instant.now(), Instant.now());

        when(providers.findAll(anyInt(), anyInt())).thenReturn(List.of(provider));
        when(providers.listModels(providerId)).thenReturn(List.of(providerModel));
        when(catalog.listGroups()).thenReturn(List.of(group));
        when(catalog.listDownstreamByGroup(groupId)).thenReturn(List.of(downstream));
        when(catalog.listRoutes(downstreamId)).thenReturn(List.of(route));
        when(prices.findEffective(any(), any(), any())).thenReturn(Optional.of(price));

        GatewaySnapshot snapshot = new DatabaseSnapshotSource(providers, catalog, prices).load();

        assertThat(snapshot.providers()).hasSize(1);
        assertThat(snapshot.providerModels()).hasSize(1);
        assertThat(snapshot.downstreamModel("smart-chat")).isPresent();
        assertThat(snapshot.downstreamModel("smart-chat").orElseThrow().price()).isEqualTo(price);
        assertThat(snapshot.routesFor(downstreamId)).hasSize(1);
    }
}
