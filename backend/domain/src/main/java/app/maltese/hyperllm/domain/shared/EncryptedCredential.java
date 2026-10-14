package app.maltese.hyperllm.domain.shared;

/**
 * Encrypted upstream credential. Never exposes the ciphertext in logs.
 */
public record EncryptedCredential(String ciphertext, String keyVersion) {

    public EncryptedCredential {
        ciphertext = DomainPreconditions.requireNonBlank(ciphertext, "ciphertext");
        keyVersion = DomainPreconditions.requireNonBlank(keyVersion, "keyVersion");
    }

    @Override
    public String toString() {
        return "EncryptedCredential[ciphertext=***, keyVersion=" + keyVersion + "]";
    }
}
