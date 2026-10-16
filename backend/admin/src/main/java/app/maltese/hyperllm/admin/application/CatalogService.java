package app.maltese.hyperllm.admin.application;

import app.maltese.hyperllm.admin.dto.CatalogDtos;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.DownstreamModel;
import app.maltese.hyperllm.domain.catalog.ModelCatalogRepository;
import app.maltese.hyperllm.domain.catalog.ModelGroup;
import app.maltese.hyperllm.domain.catalog.NewDownstreamModel;
import app.maltese.hyperllm.domain.catalog.NewModelGroup;
import app.maltese.hyperllm.domain.catalog.NewRoute;
import app.maltese.hyperllm.domain.catalog.ProviderRepository;
import app.maltese.hyperllm.domain.catalog.Route;
import app.maltese.hyperllm.domain.catalog.RoutingStrategy;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class CatalogService {

    private final ModelCatalogRepository catalog;
    private final ProviderRepository providers;
    private final AuditService audit;

    public CatalogService(
            ModelCatalogRepository catalog,
            ProviderRepository providers,
            AuditService audit
    ) {
        this.catalog = catalog;
        this.providers = providers;
        this.audit = audit;
    }

    public List<CatalogDtos.ModelGroupResponse> listGroups() {
        return catalog.listGroups().stream().map(CatalogService::map).toList();
    }

    public CatalogDtos.ModelGroupResponse getGroup(UUID id) {
        return map(loadGroup(id));
    }

    @Transactional
    public CatalogDtos.ModelGroupResponse createGroup(
            AdminPrincipal actor,
            CatalogDtos.CreateModelGroupRequest request
    ) {
        ModelGroup group = catalog.insertGroup(new NewModelGroup(
                request.name(),
                request.description(),
                request.routingStrategy() == null
                        ? RoutingStrategy.PRIORITY_WEIGHTED
                        : ServiceSupport.parseWire(
                                RoutingStrategy.class, request.routingStrategy(), "routingStrategy")));
        audit.record(actor, null, "create", "model_group", group.id().toString(), null, json(group));
        return map(group);
    }

    @Transactional
    public CatalogDtos.ModelGroupResponse updateGroup(
            AdminPrincipal actor,
            UUID id,
            CatalogDtos.UpdateModelGroupRequest request
    ) {
        ModelGroup current = loadGroup(id);
        ModelGroup updated = new ModelGroup(
                current.id(),
                request.name() == null ? current.name() : request.name(),
                request.description() == null ? current.description() : request.description(),
                request.routingStrategy() == null
                        ? current.routingStrategy()
                        : ServiceSupport.parseWire(
                                RoutingStrategy.class, request.routingStrategy(), "routingStrategy"),
                request.status() == null
                        ? current.status()
                        : ServiceSupport.parseWire(CatalogStatus.class, request.status(), "status"),
                current.createdAt(),
                current.updatedAt());
        ModelGroup saved = catalog.updateGroup(updated);
        audit.record(actor, null, "update", "model_group", saved.id().toString(), json(current), json(saved));
        return map(saved);
    }

    public List<CatalogDtos.DownstreamModelResponse> listDownstream(UUID modelGroupId) {
        loadGroup(modelGroupId);
        return catalog.listDownstreamByGroup(modelGroupId).stream()
                .map(CatalogService::map)
                .toList();
    }

    public CatalogDtos.DownstreamModelResponse getDownstream(UUID id) {
        return map(loadDownstream(id));
    }

    @Transactional
    public CatalogDtos.DownstreamModelResponse createDownstream(
            AdminPrincipal actor,
            UUID modelGroupId,
            CatalogDtos.CreateDownstreamModelRequest request
    ) {
        loadGroup(modelGroupId);
        DownstreamModel model = catalog.insertDownstream(new NewDownstreamModel(
                modelGroupId,
                request.name(),
                request.displayName(),
                capabilities(request.capabilities())));
        audit.record(actor, null, "create", "downstream_model", model.id().toString(), null, json(model));
        return map(model);
    }

    @Transactional
    public CatalogDtos.DownstreamModelResponse updateDownstream(
            AdminPrincipal actor,
            UUID id,
            CatalogDtos.UpdateDownstreamModelRequest request
    ) {
        DownstreamModel current = loadDownstream(id);
        DownstreamModel updated = new DownstreamModel(
                current.id(),
                current.modelGroupId(),
                request.name() == null ? current.name() : request.name(),
                request.displayName() == null ? current.displayName() : request.displayName(),
                request.capabilities() == null
                        ? current.capabilities()
                        : capabilities(request.capabilities()),
                request.status() == null
                        ? current.status()
                        : ServiceSupport.parseWire(CatalogStatus.class, request.status(), "status"),
                current.createdAt(),
                current.updatedAt());
        DownstreamModel saved = catalog.updateDownstream(updated);
        audit.record(actor, null, "update", "downstream_model", saved.id().toString(), json(current), json(saved));
        return map(saved);
    }

    public List<CatalogDtos.RouteResponse> listRoutes(UUID downstreamModelId) {
        loadDownstream(downstreamModelId);
        return catalog.listRoutes(downstreamModelId).stream()
                .map(CatalogService::map)
                .toList();
    }

    public CatalogDtos.RouteResponse getRoute(UUID id) {
        return map(loadRoute(id));
    }

    @Transactional
    public CatalogDtos.RouteResponse createRoute(
            AdminPrincipal actor,
            UUID downstreamModelId,
            CatalogDtos.CreateRouteRequest request
    ) {
        loadDownstream(downstreamModelId);
        providers.findModelById(request.providerModelId())
                .orElseThrow(() -> new ApiException(
                        ErrorCode.VALIDATION_FAILED, "provider model not found"));
        Route route = catalog.insertRoute(new NewRoute(
                downstreamModelId,
                request.providerModelId(),
                request.priority(),
                request.weight(),
                request.maxConcurrency()));
        audit.record(actor, null, "create", "route", route.id().toString(), null, json(route));
        return map(route);
    }

    @Transactional
    public CatalogDtos.RouteResponse updateRoute(
            AdminPrincipal actor,
            UUID id,
            CatalogDtos.UpdateRouteRequest request
    ) {
        Route current = loadRoute(id);
        Route updated = new Route(
                current.id(),
                current.downstreamModelId(),
                current.providerModelId(),
                request.priority() == null ? current.priority() : request.priority(),
                request.weight() == null ? current.weight() : request.weight(),
                request.maxConcurrency() == null
                        ? current.maxConcurrency()
                        : request.maxConcurrency(),
                request.status() == null
                        ? current.status()
                        : ServiceSupport.parseWire(CatalogStatus.class, request.status(), "status"),
                current.createdAt(),
                current.updatedAt());
        Route saved = catalog.updateRoute(updated);
        audit.record(actor, null, "update", "route", saved.id().toString(), json(current), json(saved));
        return map(saved);
    }

    private ModelGroup loadGroup(UUID id) {
        return catalog.findGroupById(id)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "model group not found"));
    }

    private DownstreamModel loadDownstream(UUID id) {
        return catalog.findDownstreamById(id)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "downstream model not found"));
    }

    private Route loadRoute(UUID id) {
        return catalog.findRouteById(id)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "route not found"));
    }

    private static ModelCapabilities capabilities(Map<String, Object> values) {
        if (values == null || values.isEmpty()) {
            return ModelCapabilities.empty();
        }
        return new ModelCapabilities(ServiceSupport.json(values));
    }

    static CatalogDtos.ModelGroupResponse map(ModelGroup group) {
        return new CatalogDtos.ModelGroupResponse(
                group.id(),
                group.name(),
                group.description(),
                group.routingStrategy().wireValue(),
                group.status().wireValue(),
                group.createdAt(),
                group.updatedAt());
    }

    static CatalogDtos.DownstreamModelResponse map(DownstreamModel model) {
        return new CatalogDtos.DownstreamModelResponse(
                model.id(),
                model.modelGroupId(),
                model.name(),
                model.displayName(),
                model.capabilities().value().values(),
                model.status().wireValue(),
                model.createdAt(),
                model.updatedAt());
    }

    static CatalogDtos.RouteResponse map(Route route) {
        return new CatalogDtos.RouteResponse(
                route.id(),
                route.downstreamModelId(),
                route.providerModelId(),
                route.priority(),
                route.weight(),
                route.maxConcurrency(),
                route.status().wireValue(),
                route.createdAt(),
                route.updatedAt());
    }

    private static JsonObject json(ModelGroup group) {
        return ServiceSupport.json(Map.of(
                "id", group.id().toString(),
                "name", group.name(),
                "routingStrategy", group.routingStrategy().wireValue(),
                "status", group.status().wireValue()));
    }

    private static JsonObject json(DownstreamModel model) {
        return ServiceSupport.json(Map.of(
                "id", model.id().toString(),
                "modelGroupId", model.modelGroupId().toString(),
                "name", model.name(),
                "status", model.status().wireValue()));
    }

    private static JsonObject json(Route route) {
        return ServiceSupport.json(Map.of(
                "id", route.id().toString(),
                "downstreamModelId", route.downstreamModelId().toString(),
                "providerModelId", route.providerModelId().toString(),
                "priority", route.priority(),
                "weight", route.weight(),
                "status", route.status().wireValue()));
    }
}
