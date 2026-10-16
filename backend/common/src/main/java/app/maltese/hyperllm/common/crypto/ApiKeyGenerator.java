package app.maltese.hyperllm.common.crypto;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.util.HexFormat;

/**
 * Generates data-plane API keys in the {@code sk-} + lower-case/digit format.
 */
public final class ApiKeyGenerator {

    public static final String PREFIX = "sk-";
    public static final int RANDOM_LENGTH = 48;
    public static final int DISPLAY_PREFIX_LENGTH = 12;

    private static final char[] ALPHABET =
            "abcdefghijklmnopqrstuvwxyz0123456789".toCharArray();
    private static final SecureRandom RANDOM = new SecureRandom();

    private ApiKeyGenerator() {
    }

    public static GeneratedApiKey generate() {
        StringBuilder value = new StringBuilder(PREFIX.length() + RANDOM_LENGTH);
        value.append(PREFIX);
        int limit = 256 - (256 % ALPHABET.length);
        while (value.length() < PREFIX.length() + RANDOM_LENGTH) {
            byte[] candidate = new byte[1];
            RANDOM.nextBytes(candidate);
            int unsigned = candidate[0] & 0xFF;
            if (unsigned < limit) {
                value.append(ALPHABET[unsigned % ALPHABET.length]);
            }
        }
        String plaintext = value.toString();
        return new GeneratedApiKey(plaintext, displayPrefix(plaintext), hash(plaintext));
    }

    public static String hash(String plaintext) {
        if (plaintext == null) {
            throw new IllegalArgumentException("api key must not be null");
        }
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            return HexFormat.of().formatHex(
                    digest.digest(plaintext.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("SHA-256 is not available", e);
        }
    }

    public static String displayPrefix(String plaintext) {
        if (plaintext == null || !plaintext.startsWith(PREFIX)
                || plaintext.length() < DISPLAY_PREFIX_LENGTH) {
            throw new IllegalArgumentException("invalid api key");
        }
        return plaintext.substring(0, DISPLAY_PREFIX_LENGTH);
    }

    public record GeneratedApiKey(String plaintext, String prefix, String hash) {

        public GeneratedApiKey {
            if (plaintext == null || !plaintext.startsWith(PREFIX)
                    || plaintext.length() != PREFIX.length() + RANDOM_LENGTH
                    || !plaintext.substring(PREFIX.length()).matches("[a-z0-9]+")) {
                throw new IllegalArgumentException("invalid generated api key");
            }
            if (prefix == null || prefix.isBlank() || hash == null || hash.isBlank()) {
                throw new IllegalArgumentException("prefix and hash must not be blank");
            }
        }
    }
}
