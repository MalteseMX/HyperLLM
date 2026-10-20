package app.maltese.hyperllm.admin.auth;

import app.maltese.hyperllm.common.auth.PasswordHasher;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;

import java.util.UUID;

@Repository
public class UserCredentialWriter {

    private final JdbcClient jdbc;
    private final PasswordHasher hasher = new PasswordHasher();

    public UserCredentialWriter(JdbcClient jdbc) {
        this.jdbc = jdbc;
    }

    public void create(UUID userId, String password) {
        jdbc.sql("""
                        insert into user_credential (user_account_id, password_hash)
                        values (?, ?)
                        on conflict (user_account_id) do nothing
                        """)
                .param(userId)
                .param(hasher.hash(password))
                .update();
    }
}
