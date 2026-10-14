package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;

import java.net.URI;
import java.time.Instant;
import java.util.Locale;
import java.util.UUID;

public record Provider(
        UUID id,
        String name,
        URI baseUrl,
        EncryptedCredential credential,
        CatalogStatus status,
        Instant createdAt,
        Instant updatedAt
) {

    public Provider {
        id = DomainPreconditions.requireNonNull(id, "id");
        name = DomainPreconditions.requireNonBlank(name, "name");
        baseUrl = validateBaseUrl(baseUrl);
        status = DomainPreconditions.requireNonNull(status, "status");
        createdAt = DomainPreconditions.requireNonNull(createdAt, "createdAt");
        updatedAt = DomainPreconditions.requireNonNull(updatedAt, "updatedAt");
    }

    public static URI validateBaseUrl(URI baseUrl) {
        DomainPreconditions.requireNonNull(baseUrl, "baseUrl");
        if (!baseUrl.isAbsolute() || baseUrl.getHost() == null) {
            throw new IllegalArgumentException("baseUrl must be an absolute URL with a host");
        }
        String scheme = baseUrl.getScheme().toLowerCase(Locale.ROOT);
        if (!scheme.equals("http") && !scheme.equals("https")) {
            throw new IllegalArgumentException("baseUrl must use http or https");
        }
        if (baseUrl.getUserInfo() != null) {
            throw new IllegalArgumentException("baseUrl must not contain user info");
        }
        if (baseUrl.getQuery() != null || baseUrl.getFragment() != null) {
            throw new IllegalArgumentException("baseUrl must not contain a query or fragment");
        }
        return baseUrl;
    }
}
