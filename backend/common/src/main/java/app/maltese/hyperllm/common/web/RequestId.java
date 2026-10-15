package app.maltese.hyperllm.common.web;

import java.util.UUID;
import java.util.regex.Pattern;

/**
 * Control-plane request correlation ID.
 */
public record RequestId(String value) {

    public static final String HEADER = "X-Request-Id";

    private static final int MAX_LENGTH = 128;
    private static final Pattern PATTERN = Pattern.compile("^[A-Za-z0-9._:-]+$");

    public RequestId {
        if (value == null) {
            throw new IllegalArgumentException("request id must not be null");
        }
        String trimmed = value.trim();
        if (trimmed.isEmpty()) {
            throw new IllegalArgumentException("request id must not be blank");
        }
        if (trimmed.length() > MAX_LENGTH) {
            throw new IllegalArgumentException("request id is too long");
        }
        if (!PATTERN.matcher(trimmed).matches()) {
            throw new IllegalArgumentException("request id contains invalid characters");
        }
        value = trimmed;
    }

    public static RequestId generate() {
        return new RequestId(UUID.randomUUID().toString());
    }

    public static String resolveOrGenerate(String rawValue) {
        if (rawValue == null || rawValue.isBlank()) {
            return generate().value();
        }
        try {
            return new RequestId(rawValue).value();
        } catch (IllegalArgumentException ignored) {
            return generate().value();
        }
    }

    @Override
    public String toString() {
        return value;
    }
}
