package app.maltese.hyperllm.domain.account;

import app.maltese.hyperllm.domain.apikey.ApiKey;
import app.maltese.hyperllm.domain.apikey.ApiKeyStatus;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class ApiKeyModelTest {

    private static final Instant NOW = Instant.parse("2026-01-01T00:00:00Z");

    @Test
    void revokedStatusRequiresRevokedAt() {
        assertThatThrownBy(() -> key(ApiKeyStatus.REVOKED, null))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void revokeSetsStatusAndTimestamp() {
        ApiKey revoked = key(ApiKeyStatus.ACTIVE, null).revoke(NOW);

        assertThat(revoked.status()).isEqualTo(ApiKeyStatus.REVOKED);
        assertThat(revoked.revokedAt()).isEqualTo(NOW);
    }

    private static ApiKey key(ApiKeyStatus status, Instant revokedAt) {
        return new ApiKey(
                UUID.randomUUID(),
                UUID.randomUUID(),
                UUID.randomUUID(),
                "default",
                "hlm_abc",
                "hash",
                status,
                null,
                null,
                NOW,
                revokedAt);
    }
}
