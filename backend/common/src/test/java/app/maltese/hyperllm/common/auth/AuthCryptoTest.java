package app.maltese.hyperllm.common.auth;

import org.junit.jupiter.api.Test;

import java.time.Instant;

import static org.assertj.core.api.Assertions.assertThat;

class AuthCryptoTest {

    @Test
    void passwordHashesVerify() {
        PasswordHasher hasher = new PasswordHasher();
        String encoded = hasher.hash("correct horse battery staple");

        assertThat(hasher.verify("correct horse battery staple", encoded)).isTrue();
        assertThat(hasher.verify("wrong", encoded)).isFalse();
    }

    @Test
    void totpMatchesRfcVector() {
        String secret = Base32.encode("12345678901234567890".getBytes());

        assertThat(Totp.verify(secret, "287082", Instant.ofEpochSecond(59))).isTrue();
        assertThat(Totp.verify(secret, "000000", Instant.ofEpochSecond(59))).isFalse();
    }

    @Test
    void base32RoundTrips() {
        byte[] input = new byte[]{1, 2, 3, 4, 5, 6, 7, 8, 9, 10};

        assertThat(Base32.decode(Base32.encode(input))).isEqualTo(input);
    }

    @Test
    void recoveryCodesAreOneWay() {
        RecoveryCodes.Generated generated = RecoveryCodes.generate();

        assertThat(generated.plaintext()).hasSize(RecoveryCodes.COUNT);
        assertThat(generated.hashes()).hasSize(RecoveryCodes.COUNT);
        assertThat(generated.hashes())
                .contains(RecoveryCodes.hash(generated.plaintext().get(0)));
    }
}
