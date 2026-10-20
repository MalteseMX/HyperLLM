package app.maltese.hyperllm.admin.auth;

import app.maltese.hyperllm.domain.account.AdminAccount;
import app.maltese.hyperllm.domain.account.AdminAccountRepository;
import app.maltese.hyperllm.domain.account.NewAdminAccount;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.stereotype.Component;

/**
 * Creates the first administrator when the environment explicitly provides
 * bootstrap credentials. No credential is written into migrations.
 */
@Component
public class AdminBootstrap implements ApplicationRunner {

    private final AdminAccountRepository admins;
    private final AdminAuthService auth;
    private final String email;
    private final String password;

    public AdminBootstrap(
            AdminAccountRepository admins,
            AdminAuthService auth,
            @Value("${HYPERLLM_BOOTSTRAP_ADMIN_EMAIL:}") String email,
            @Value("${HYPERLLM_BOOTSTRAP_ADMIN_PASSWORD:}") String password
    ) {
        this.admins = admins;
        this.auth = auth;
        this.email = email;
        this.password = password;
    }

    @Override
    public void run(ApplicationArguments args) {
        if (email == null || email.isBlank() || password == null || password.isBlank()) {
            return;
        }
        String normalized = email.trim().toLowerCase(java.util.Locale.ROOT);
        AdminAccount account = admins.findByEmail(normalized)
                .orElseGet(() -> admins.insert(new NewAdminAccount(normalized, "Bootstrap Admin", "admin")));
        auth.createCredential(account.id(), password);
    }
}
