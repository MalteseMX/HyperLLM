package app.maltese.hyperllm.admin.auth;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;
import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.ObjectMapper;

import java.time.Instant;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

@Repository
public class AdminAuthRepository {

    private static final TypeReference<List<String>> STRING_LIST = new TypeReference<>() {
    };

    private final JdbcClient jdbc;
    private final ObjectMapper objectMapper;

    public AdminAuthRepository(JdbcClient jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    public Optional<AuthAccount> findByEmail(String email) {
        return jdbc.sql("""
                        select a.id, a.email, a.display_name, a.role, a.status,
                               c.password_hash, c.totp_secret_ciphertext, c.totp_enabled,
                               c.recovery_codes, c.failed_attempts, c.locked_until
                          from admin_account a
                          left join admin_credential c on c.admin_account_id = a.id
                         where a.email = ?
                        """)
                .param(email)
                .query(this::mapAccount)
                .optional();
    }

    public Optional<AuthAccount> findById(UUID id) {
        return jdbc.sql("""
                        select a.id, a.email, a.display_name, a.role, a.status,
                               c.password_hash, c.totp_secret_ciphertext, c.totp_enabled,
                               c.recovery_codes, c.failed_attempts, c.locked_until
                          from admin_account a
                          left join admin_credential c on c.admin_account_id = a.id
                         where a.id = ?
                        """)
                .param(id)
                .query(this::mapAccount)
                .optional();
    }

    public java.util.Set<UUID> findTotpEnabled(java.util.Collection<UUID> adminIds) {
        if (adminIds.isEmpty()) {
            return java.util.Set.of();
        }
        return new java.util.HashSet<>(jdbc.sql("""
                        select admin_account_id
                          from admin_credential
                         where totp_enabled
                           and admin_account_id in (:ids)
                        """)
                .param("ids", adminIds)
                .query(UUID.class)
                .list());
    }

    public void createCredential(UUID adminId, String passwordHash) {
        jdbc.sql("""
                        insert into admin_credential (admin_account_id, password_hash)
                        values (?, ?)
                        on conflict (admin_account_id) do nothing
                        """)
                .param(adminId)
                .param(passwordHash)
                .update();
    }

    public void updateTotp(UUID adminId, String secretCiphertext, boolean enabled) {
        jdbc.sql("""
                        update admin_credential
                           set totp_secret_ciphertext = ?, totp_enabled = ?, updated_at = now()
                         where admin_account_id = ?
                        """)
                .param(secretCiphertext)
                .param(enabled)
                .param(adminId)
                .update();
    }

    public void updateRecoveryCodes(UUID adminId, List<String> hashes) {
        jdbc.sql("""
                        update admin_credential
                           set recovery_codes = ?::jsonb, updated_at = now()
                         where admin_account_id = ?
                        """)
                .param(write(hashes))
                .param(adminId)
                .update();
    }

    public void incrementFailures(UUID adminId, int maxFailures, long lockSeconds) {
        jdbc.sql("""
                        update admin_credential
                           set failed_attempts = failed_attempts + 1,
                               locked_until = case
                                   when failed_attempts + 1 >= ? then now() + make_interval(secs => ?)
                                   else locked_until
                               end,
                               updated_at = now()
                         where admin_account_id = ?
                        """)
                .param(maxFailures)
                .param(lockSeconds)
                .param(adminId)
                .update();
    }

    public void clearFailures(UUID adminId) {
        jdbc.sql("""
                        update admin_credential
                           set failed_attempts = 0, locked_until = null, updated_at = now()
                         where admin_account_id = ?
                        """)
                .param(adminId)
                .update();
    }

    public UUID insertSession(
            UUID adminId,
            String accessHash,
            String refreshHash,
            Instant accessExpiresAt,
            Instant refreshExpiresAt
    ) {
        return jdbc.sql("""
                        insert into admin_session
                            (admin_account_id, access_token_hash, refresh_token_hash,
                             access_expires_at, refresh_expires_at)
                        values (?, ?, ?, ?, ?)
                        returning id
                        """)
                .param(adminId)
                .param(accessHash)
                .param(refreshHash)
                .param(OffsetDateTime.parse(accessExpiresAt.toString()))
                .param(OffsetDateTime.parse(refreshExpiresAt.toString()))
                .query(UUID.class)
                .single();
    }

    public Optional<AuthSession> findByAccessHash(String hash) {
        return jdbc.sql("""
                        select id, admin_account_id, access_token_hash, refresh_token_hash,
                               access_expires_at, refresh_expires_at, revoked_at
                          from admin_session
                         where access_token_hash = ?
                        """)
                .param(hash)
                .query(this::mapSession)
                .optional();
    }

    public Optional<AuthSession> findByRefreshHash(String hash) {
        return jdbc.sql("""
                        select id, admin_account_id, access_token_hash, refresh_token_hash,
                               access_expires_at, refresh_expires_at, revoked_at
                          from admin_session
                         where refresh_token_hash = ?
                        """)
                .param(hash)
                .query(this::mapSession)
                .optional();
    }

    public void rotateSession(
            UUID sessionId,
            String accessHash,
            String refreshHash,
            Instant accessExpiresAt,
            Instant refreshExpiresAt
    ) {
        jdbc.sql("""
                        update admin_session
                           set access_token_hash = ?, refresh_token_hash = ?,
                               access_expires_at = ?, refresh_expires_at = ?,
                               last_used_at = now()
                         where id = ? and revoked_at is null
                        """)
                .param(accessHash)
                .param(refreshHash)
                .param(OffsetDateTime.parse(accessExpiresAt.toString()))
                .param(OffsetDateTime.parse(refreshExpiresAt.toString()))
                .param(sessionId)
                .update();
    }

    public void revokeByAccessHash(String hash) {
        jdbc.sql("""
                        update admin_session
                           set revoked_at = now()
                         where access_token_hash = ? and revoked_at is null
                        """)
                .param(hash)
                .update();
    }

    private AuthAccount mapAccount(java.sql.ResultSet rs, int row) throws java.sql.SQLException {
        String recoveryJson = rs.getString("recovery_codes");
        return new AuthAccount(
                rs.getObject("id", UUID.class),
                rs.getString("email"),
                rs.getString("display_name"),
                rs.getString("role"),
                rs.getString("status"),
                rs.getString("password_hash"),
                rs.getString("totp_secret_ciphertext"),
                rs.getBoolean("totp_enabled"),
                recoveryJson == null ? List.of() : read(recoveryJson),
                rs.getInt("failed_attempts"),
                instant(rs.getObject("locked_until", OffsetDateTime.class)));
    }

    private AuthSession mapSession(java.sql.ResultSet rs, int row) throws java.sql.SQLException {
        return new AuthSession(
                rs.getObject("id", UUID.class),
                rs.getObject("admin_account_id", UUID.class),
                rs.getString("access_token_hash"),
                rs.getString("refresh_token_hash"),
                instant(rs.getObject("access_expires_at", OffsetDateTime.class)),
                instant(rs.getObject("refresh_expires_at", OffsetDateTime.class)),
                instant(rs.getObject("revoked_at", OffsetDateTime.class)));
    }

    private List<String> read(String json) {
        try {
            return objectMapper.readValue(json, STRING_LIST);
        } catch (RuntimeException e) {
            throw new IllegalStateException("invalid recovery code data", e);
        }
    }

    private String write(List<String> hashes) {
        try {
            return objectMapper.writeValueAsString(hashes);
        } catch (RuntimeException e) {
            throw new IllegalStateException("could not write recovery codes", e);
        }
    }

    private static Instant instant(OffsetDateTime value) {
        return value == null ? null : value.toInstant();
    }

    public record AuthAccount(
            UUID id,
            String email,
            String displayName,
            String role,
            String status,
            String passwordHash,
            String totpSecretCiphertext,
            boolean totpEnabled,
            List<String> recoveryCodeHashes,
            int failedAttempts,
            Instant lockedUntil
    ) {
    }

    public record AuthSession(
            UUID id,
            UUID accountId,
            String accessTokenHash,
            String refreshTokenHash,
            Instant accessExpiresAt,
            Instant refreshExpiresAt,
            Instant revokedAt
    ) {
    }
}
