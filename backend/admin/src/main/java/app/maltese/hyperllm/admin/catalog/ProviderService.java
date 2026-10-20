package app.maltese.hyperllm.admin.catalog;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.crypto.CredentialCipher;
import app.maltese.hyperllm.common.crypto.EncryptedSecret;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.NewProvider;
import app.maltese.hyperllm.domain.catalog.NewProviderModel;
import app.maltese.hyperllm.domain.catalog.Provider;
import app.maltese.hyperllm.domain.catalog.ProviderModel;
import app.maltese.hyperllm.domain.catalog.ProviderRepository;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.net.URI;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class ProviderService {

    private final ProviderRepository providers;
    private final AuditService audit;
    private final String credentialKey;
    private final String credentialKeyVersion;

    public ProviderService(
            ProviderRepository providers,
            AuditService audit,
            @Value("${hyperllm.credentials.key:}") String credentialKey,
            @Value("${hyperllm.credentials.key-version:v1}") String credentialKeyVersion
    ) {
        this.providers = providers;
        this.audit = audit;
        this.credentialKey = credentialKey;
        this.credentialKeyVersion = credentialKeyVersion;
    }

    public PageResult<ProviderDtos.ProviderResponse> list(PageRequest page) {
        List<ProviderDtos.ProviderResponse> items = providers
                .findAll(page.limit(), page.offset())
                .stream()
                .map(ProviderService::map)
                .toList();
        return PageResult.of(items, page, null);
    }

    public ProviderDtos.ProviderResponse get(UUID id) {
        return map(load(id));
    }

    public List<ProviderDtos.ProviderModelResponse> listModels(UUID providerId) {
        load(providerId);
        return providers.listModels(providerId).stream()
                .map(ProviderService::map)
                .toList();
    }

    public ProviderDtos.ProviderModelResponse getModel(UUID id) {
        return map(loadModel(id));
    }

    @Transactional
    public ProviderDtos.ProviderResponse create(
            AdminPrincipal actor,
            ProviderDtos.CreateProviderRequest request
    ) {
        Provider provider = providers.insert(new NewProvider(
                request.name(),
                parseUri(request.baseUrl()),
                encrypt(request.credential())));
        audit.record(
                actor,
                null,
                "create",
                "provider",
                provider.id().toString(),
                null,
                json(provider));
        return map(provider);
    }

    @Transactional
    public ProviderDtos.ProviderResponse update(
            AdminPrincipal actor,
            UUID id,
            ProviderDtos.UpdateProviderRequest request
    ) {
        Provider current = load(id);
        Provider updated = new Provider(
                current.id(),
                request.name() == null ? current.name() : request.name(),
                request.baseUrl() == null ? current.baseUrl() : parseUri(request.baseUrl()),
                current.credential(),
                request.status() == null
                        ? current.status()
                        : WireEnums.fromWire(CatalogStatus.class, request.status()),
                current.createdAt(),
                current.updatedAt());
        Provider saved = providers.update(updated);
        audit.record(
                actor,
                null,
                "update",
                "provider",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    @Transactional
    public ProviderDtos.ProviderResponse setCredential(
            AdminPrincipal actor,
            UUID id,
            ProviderDtos.SetCredentialRequest request
    ) {
        Provider current = load(id);
        Provider updated = new Provider(
                current.id(),
                current.name(),
                current.baseUrl(),
                encrypt(request.credential()),
                current.status(),
                current.createdAt(),
                current.updatedAt());
        Provider saved = providers.update(updated);
        audit.record(
                actor,
                null,
                "rotate",
                "provider",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    @Transactional
    public ProviderDtos.ProviderResponse deleteCredential(AdminPrincipal actor, UUID id) {
        Provider current = load(id);
        Provider updated = new Provider(
                current.id(),
                current.name(),
                current.baseUrl(),
                null,
                current.status(),
                current.createdAt(),
                current.updatedAt());
        Provider saved = providers.update(updated);
        audit.record(
                actor,
                null,
                "delete",
                "provider",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    @Transactional
    public ProviderDtos.ProviderModelResponse createModel(
            AdminPrincipal actor,
            UUID providerId,
            ProviderDtos.CreateProviderModelRequest request
    ) {
        load(providerId);
        ProviderModel model = providers.insertModel(new NewProviderModel(
                providerId,
                request.upstreamModel(),
                WireEnums.fromWire(
                        UpstreamProtocol.class, request.protocol()),
                capabilities(request.capabilities())));
        audit.record(
                actor,
                null,
                "create",
                "provider_model",
                model.id().toString(),
                null,
                json(model));
        return map(model);
    }

    @Transactional
    public ProviderDtos.ProviderModelResponse updateModel(
            AdminPrincipal actor,
            UUID id,
            ProviderDtos.UpdateProviderModelRequest request
    ) {
        ProviderModel current = loadModel(id);
        ProviderModel updated = new ProviderModel(
                current.id(),
                current.providerId(),
                request.upstreamModel() == null
                        ? current.upstreamModel()
                        : request.upstreamModel(),
                request.protocol() == null
                        ? current.protocol()
                        : WireEnums.fromWire(
                                UpstreamProtocol.class, request.protocol()),
                request.capabilities() == null
                        ? current.capabilities()
                        : capabilities(request.capabilities()),
                request.status() == null
                        ? current.status()
                        : WireEnums.fromWire(CatalogStatus.class, request.status()),
                current.createdAt(),
                current.updatedAt());
        ProviderModel saved = providers.updateModel(updated);
        audit.record(
                actor,
                null,
                "update",
                "provider_model",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    private Provider load(UUID id) {
        return providers.findById(id)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "provider not found"));
    }

    private ProviderModel loadModel(UUID id) {
        return providers.findModelById(id)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "provider model not found"));
    }

    private EncryptedCredential encrypt(String plaintext) {
        if (plaintext == null || plaintext.isBlank()) {
            return null;
        }
        EncryptedSecret secret = cipher().encrypt(plaintext);
        return new EncryptedCredential(secret.ciphertext(), secret.keyVersion());
    }

    private CredentialCipher cipher() {
        if (credentialKey == null || credentialKey.isBlank()) {
            throw new ApiException(
                    ErrorCode.SERVICE_UNAVAILABLE,
                    "credential encryption is not configured");
        }
        try {
            return new CredentialCipher(
                    Base64.getDecoder().decode(credentialKey), credentialKeyVersion);
        } catch (IllegalArgumentException e) {
            throw new ApiException(
                    ErrorCode.SERVICE_UNAVAILABLE,
                    "credential encryption key is invalid");
        }
    }

    private static URI parseUri(String value) {
        try {
            URI uri = URI.create(value);
            String path = uri.getPath();
            if (path == null || path.isEmpty() || "/".equals(path)) {
                return URI.create(value.replaceAll("/+$", "") + "/v1");
            }
            return uri;
        } catch (IllegalArgumentException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Invalid baseUrl");
        }
    }

    private static ModelCapabilities capabilities(Map<String, Object> values) {
        if (values == null || values.isEmpty()) {
            return ModelCapabilities.empty();
        }
        return new ModelCapabilities(JsonObject.of(values));
    }

    static ProviderDtos.ProviderResponse map(Provider provider) {
        return new ProviderDtos.ProviderResponse(
                provider.id(),
                provider.name(),
                provider.baseUrl().toString(),
                provider.credential() != null,
                provider.status().wireValue(),
                provider.createdAt(),
                provider.updatedAt());
    }

    static ProviderDtos.ProviderModelResponse map(ProviderModel model) {
        return new ProviderDtos.ProviderModelResponse(
                model.id(),
                model.providerId(),
                model.upstreamModel(),
                model.protocol().wireValue(),
                model.capabilities().value().values(),
                model.status().wireValue(),
                model.createdAt(),
                model.updatedAt());
    }

    private static JsonObject json(Provider provider) {
        return JsonObject.of(Map.of(
                "id", provider.id().toString(),
                "name", provider.name(),
                "baseUrl", provider.baseUrl().toString(),
                "hasCredential", provider.credential() != null,
                "status", provider.status().wireValue()));
    }

    private static JsonObject json(ProviderModel model) {
        return JsonObject.of(Map.of(
                "id", model.id().toString(),
                "providerId", model.providerId().toString(),
                "upstreamModel", model.upstreamModel(),
                "protocol", model.protocol().wireValue(),
                "status", model.status().wireValue()));
    }
}
