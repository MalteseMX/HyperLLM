package app.maltese.hyperllm.admin.security;

import java.util.UUID;

/**
 * Authenticated platform administrator.
 */
public record AdminPrincipal(UUID id, String email, String role) {

    public static final String ATTRIBUTE = "hyperllm.adminPrincipal";
    public static final String HEADER = "X-Admin-Id";

    public AdminPrincipal {
        if (id == null) {
            throw new IllegalArgumentException("id must not be null");
        }
        if (email == null || email.isBlank()) {
            throw new IllegalArgumentException("email must not be blank");
        }
        if (role == null || role.isBlank()) {
            throw new IllegalArgumentException("role must not be blank");
        }
    }
}
