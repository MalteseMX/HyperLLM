package app.maltese.hyperllm.domain.account;

import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class AccountModelTest {

    private static final Instant NOW = Instant.parse("2026-01-01T00:00:00Z");

    @Test
    void normalizesUserEmail() {
        UserAccount account = new UserAccount(
                UUID.randomUUID(), "  User@Example.COM ", null,
                UserAccountStatus.ACTIVE, NOW, NOW);

        assertThat(account.email()).isEqualTo("user@example.com");
    }

    @Test
    void adminAndUserStatusTypesAreSeparate() {
        AdminAccount admin = new AdminAccount(
                UUID.randomUUID(), "admin@example.com", null, "admin",
                AdminAccountStatus.ACTIVE, NOW, NOW);

        assertThat(admin.status()).isInstanceOf(AdminAccountStatus.class);
        assertThat(UserAccountStatus.ACTIVE).isNotInstanceOf(AdminAccountStatus.class);
    }

    @Test
    void rejectsEmailWithoutDomain() {
        assertThatThrownBy(() -> new NewUserAccount("user@", null))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
