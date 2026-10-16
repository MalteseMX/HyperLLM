package app.maltese.hyperllm.console.security;

import java.util.UUID;

/**
 * Authenticated end user for the workspace console.
 */
public record UserPrincipal(UUID id, String email) {

    public static final String ATTRIBUTE = "hyperllm.userPrincipal";
    public static final String HEADER = "X-User-Id";

    public UserPrincipal {
        if (id == null) {
            throw new IllegalArgumentException("id must not be null");
        }
        if (email == null || email.isBlank()) {
            throw new IllegalArgumentException("email must not be blank");
        }
    }
}
