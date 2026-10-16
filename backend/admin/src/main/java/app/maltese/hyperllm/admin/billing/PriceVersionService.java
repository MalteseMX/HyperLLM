package app.maltese.hyperllm.admin.billing;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.common.error.FieldError;
import app.maltese.hyperllm.domain.billing.NewPriceVersion;
import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.billing.PriceVersionRepository;
import app.maltese.hyperllm.domain.catalog.ModelCatalogRepository;
import app.maltese.hyperllm.domain.catalog.ProviderRepository;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.Money;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.math.BigDecimal;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class PriceVersionService {

    private final PriceVersionRepository prices;
    private final ModelCatalogRepository catalog;
    private final ProviderRepository providers;
    private final AuditService audit;

    public PriceVersionService(
            PriceVersionRepository prices,
            ModelCatalogRepository catalog,
            ProviderRepository providers,
            AuditService audit
    ) {
        this.prices = prices;
        this.catalog = catalog;
        this.providers = providers;
        this.audit = audit;
    }

    public List<PriceDtos.PriceVersionResponse> list(String scopeValue, UUID targetId) {
        if (scopeValue == null || scopeValue.isBlank()) {
            throw new ApiException(
                    ErrorCode.VALIDATION_FAILED,
                    "scope and targetId are required",
                    List.of(new FieldError("scope", "required", "scope and targetId are required")));
        }
        return list(WireEnums.fromWire(PriceScope.class, scopeValue), targetId);
    }

    private List<PriceDtos.PriceVersionResponse> list(PriceScope scope, UUID targetId) {
        if (targetId == null) {
            throw new ApiException(
                    ErrorCode.VALIDATION_FAILED,
                    "scope and targetId are required",
                    List.of(new FieldError("targetId", "required", "targetId is required")));
        }
        return prices.listByTarget(scope, targetId).stream()
                .map(PriceVersionService::map)
                .toList();
    }

    public PriceDtos.PriceVersionResponse get(UUID id) {
        return map(load(id));
    }

    @Transactional
    public PriceDtos.PriceVersionResponse create(
            AdminPrincipal actor,
            PriceDtos.CreatePriceVersionRequest request
    ) {
        PriceScope scope = WireEnums.fromWire(PriceScope.class, request.scope());
        CurrencyCode currency = parseCurrency(request.currency());
        if (scope == PriceScope.DOWNSTREAM) {
            if (request.downstreamModelId() == null || request.providerModelId() != null) {
                throw new ApiException(
                        ErrorCode.VALIDATION_FAILED,
                        "downstream price requires only downstreamModelId");
            }
            catalog.findDownstreamById(request.downstreamModelId())
                    .orElseThrow(() -> new ApiException(
                            ErrorCode.VALIDATION_FAILED, "downstream model not found"));
        } else {
            if (request.providerModelId() == null || request.downstreamModelId() != null) {
                throw new ApiException(
                        ErrorCode.VALIDATION_FAILED,
                        "provider price requires only providerModelId");
            }
            providers.findModelById(request.providerModelId())
                    .orElseThrow(() -> new ApiException(
                            ErrorCode.VALIDATION_FAILED, "provider model not found"));
        }

        PriceVersion price = prices.insert(new NewPriceVersion(
                scope,
                request.downstreamModelId(),
                request.providerModelId(),
                currency,
                money(request.inputPerMillion(), currency, "inputPerMillion"),
                money(request.outputPerMillion(), currency, "outputPerMillion"),
                money(request.cacheReadPerMillion(), currency, "cacheReadPerMillion"),
                money(request.cacheWritePerMillion(), currency, "cacheWritePerMillion"),
                request.effectiveAt()));
        audit.record(actor, null, "create", "price_version", price.id().toString(), null, json(price));
        return map(price);
    }

    private PriceVersion load(UUID id) {
        return prices.findById(id)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "price version not found"));
    }

    private static CurrencyCode parseCurrency(String value) {
        try {
            return CurrencyCode.of(value);
        } catch (IllegalArgumentException e) {
            throw new ApiException(
                    ErrorCode.VALIDATION_FAILED,
                    "Invalid currency",
                    List.of(new FieldError("currency", "invalid", "invalid currency")));
        }
    }

    private static Money money(String value, CurrencyCode currency, String field) {
        try {
            return Money.nonNegative(new BigDecimal(value), currency);
        } catch (IllegalArgumentException e) {
            throw new ApiException(
                    ErrorCode.VALIDATION_FAILED,
                    "Invalid " + field,
                    List.of(new FieldError(field, "invalid", "invalid decimal value")));
        }
    }

    static PriceDtos.PriceVersionResponse map(PriceVersion price) {
        return new PriceDtos.PriceVersionResponse(
                price.id(),
                price.scope().wireValue(),
                price.downstreamModelId(),
                price.providerModelId(),
                price.currency().code(),
                price.inputPerMillion().amount().toPlainString(),
                price.outputPerMillion().amount().toPlainString(),
                price.cacheReadPerMillion().amount().toPlainString(),
                price.cacheWritePerMillion().amount().toPlainString(),
                price.effectiveAt(),
                price.createdAt());
    }

    private static JsonObject json(PriceVersion price) {
        return JsonObject.of(Map.of(
                "id", price.id().toString(),
                "scope", price.scope().wireValue(),
                "currency", price.currency().code(),
                "effectiveAt", price.effectiveAt().toString()));
    }
}
