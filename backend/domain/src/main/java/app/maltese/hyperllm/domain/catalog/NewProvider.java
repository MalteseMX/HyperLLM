package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;

import java.net.URI;

public record NewProvider(String name, URI baseUrl, EncryptedCredential credential) {

    public NewProvider {
        name = DomainPreconditions.requireNonBlank(name, "name");
        baseUrl = Provider.validateBaseUrl(baseUrl);
    }
}
