package app.maltese.hyperllm.domain.shared;

import java.util.Locale;

/**
 * Email normalization shared by user and admin accounts.
 */
public final class Emails {

    private Emails() {
    }

    public static String normalize(String email) {
        String normalized = DomainPreconditions.requireNonBlank(email, "email")
                .toLowerCase(Locale.ROOT);
        if (normalized.indexOf(' ') >= 0) {
            throw new IllegalArgumentException("email must not contain spaces");
        }
        int at = normalized.indexOf('@');
        if (at <= 0 || at == normalized.length() - 1) {
            throw new IllegalArgumentException("email must contain a local part and a domain");
        }
        return normalized;
    }
}
