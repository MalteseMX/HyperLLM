package app.maltese.hyperllm.common.crypto;

import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class ApiKeyGeneratorTest {

    @Test
    void generatesSkKeyWithLowercaseAndDigits() {
        ApiKeyGenerator.GeneratedApiKey key = ApiKeyGenerator.generate();

        assertThat(key.plaintext()).matches("^sk-[a-z0-9]{48}$");
        assertThat(key.prefix()).isEqualTo(key.plaintext().substring(0, 12));
        assertThat(key.hash()).matches("^[0-9a-f]{64}$");
        assertThat(key.hash()).isEqualTo(ApiKeyGenerator.hash(key.plaintext()));
    }

    @Test
    void hashesDeterministically() {
        String plaintext = "sk-" + "a".repeat(48);

        assertThat(ApiKeyGenerator.hash(plaintext))
                .isEqualTo(ApiKeyGenerator.hash(plaintext));
    }
}
