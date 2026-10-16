package app.maltese.hyperllm.common.crypto;

import org.junit.jupiter.api.Test;

import java.util.Arrays;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class CredentialCipherTest {

    private static final byte[] KEY = new byte[32];

    static {
        Arrays.fill(KEY, (byte) 7);
    }

    @Test
    void encryptsAndDecrypts() {
        CredentialCipher cipher = new CredentialCipher(KEY, "v1");

        EncryptedSecret secret = cipher.encrypt("provider-secret");

        assertThat(secret.ciphertext()).doesNotContain("provider-secret");
        assertThat(secret.keyVersion()).isEqualTo("v1");
        assertThat(cipher.decrypt(secret)).isEqualTo("provider-secret");
    }

    @Test
    void rejectsDifferentKeyVersion() {
        CredentialCipher cipher = new CredentialCipher(KEY, "v2");
        EncryptedSecret secret = new CredentialCipher(KEY, "v1").encrypt("secret");

        assertThatThrownBy(() -> cipher.decrypt(secret))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsWrongKeyLength() {
        assertThatThrownBy(() -> new CredentialCipher(new byte[16], "v1"))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
