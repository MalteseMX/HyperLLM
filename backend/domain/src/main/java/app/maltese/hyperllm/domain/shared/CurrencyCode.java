package app.maltese.hyperllm.domain.shared;

import java.util.Locale;
import java.util.regex.Pattern;

/**
 * ISO-4217-like three-letter currency code, matching the database check.
 */
public record CurrencyCode(String code) {

    private static final Pattern PATTERN = Pattern.compile("^[A-Z]{3}$");

    public CurrencyCode {
        String normalized = DomainPreconditions.requireNonBlank(code, "code")
                .toUpperCase(Locale.ROOT);
        if (!PATTERN.matcher(normalized).matches()) {
            throw new IllegalArgumentException("currency code must be three uppercase letters");
        }
        code = normalized;
    }

    public static CurrencyCode of(String code) {
        return new CurrencyCode(code);
    }

    @Override
    public String toString() {
        return code;
    }
}
