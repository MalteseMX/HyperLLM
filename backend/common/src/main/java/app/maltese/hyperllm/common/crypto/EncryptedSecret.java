package app.maltese.hyperllm.common.crypto;

/**
 * Encrypted secret with the key version used to produce it.
 */
public record EncryptedSecret(String ciphertext, String keyVersion) {

    public EncryptedSecret {
        if (ciphertext == null || ciphertext.isBlank()) {
            throw new IllegalArgumentException("ciphertext must not be blank");
        }
        if (keyVersion == null || keyVersion.isBlank()) {
            throw new IllegalArgumentException("keyVersion must not be blank");
        }
    }

    @Override
    public String toString() {
        return "EncryptedSecret[ciphertext=***, keyVersion=" + keyVersion + "]";
    }
}
