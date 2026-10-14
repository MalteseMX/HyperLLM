package app.maltese.hyperllm.domain.catalog;

import org.junit.jupiter.api.Test;

import java.net.URI;
import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThatThrownBy;

class CatalogModelTest {

    private static final Instant NOW = Instant.parse("2026-01-01T00:00:00Z");

    @Test
    void rejectsNonHttpProviderUrl() {
        assertThatThrownBy(() -> Provider.validateBaseUrl(URI.create("ftp://example.com")))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsProviderUrlWithUserInfo() {
        assertThatThrownBy(() -> Provider.validateBaseUrl(URI.create("https://user:pass@example.com")))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsNegativeRouteWeight() {
        assertThatThrownBy(() -> new NewRoute(
                UUID.randomUUID(), UUID.randomUUID(), 0, -1, null))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsZeroMaxConcurrency() {
        assertThatThrownBy(() -> new NewRoute(
                UUID.randomUUID(), UUID.randomUUID(), 0, 1, 0))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void validatesRouteRecord() {
        new Route(
                UUID.randomUUID(),
                UUID.randomUUID(),
                UUID.randomUUID(),
                0,
                1,
                null,
                CatalogStatus.ACTIVE,
                NOW,
                NOW);
    }
}
