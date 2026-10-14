package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.DownstreamModel;
import app.maltese.hyperllm.domain.catalog.ModelCatalogRepository;
import app.maltese.hyperllm.domain.catalog.ModelGroup;
import app.maltese.hyperllm.domain.catalog.NewDownstreamModel;
import app.maltese.hyperllm.domain.catalog.NewModelGroup;
import app.maltese.hyperllm.domain.catalog.NewRoute;
import app.maltese.hyperllm.domain.catalog.Route;
import app.maltese.hyperllm.domain.catalog.RoutingStrategy;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.persistence.jooq.tables.records.DownstreamModelRecord;
import app.maltese.hyperllm.persistence.jooq.tables.records.ModelGroupRecord;
import app.maltese.hyperllm.persistence.jooq.tables.records.RouteRecord;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;
import tools.jackson.databind.ObjectMapper;

import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.DOWNSTREAM_MODEL;
import static app.maltese.hyperllm.persistence.jooq.Tables.MODEL_GROUP;
import static app.maltese.hyperllm.persistence.jooq.Tables.ROUTE;

@Repository
public final class JooqModelCatalogRepository implements ModelCatalogRepository {

    private final DSLContext dsl;
    private final ObjectMapper objectMapper;

    public JooqModelCatalogRepository(DSLContext dsl, ObjectMapper objectMapper) {
        this.dsl = dsl;
        this.objectMapper = objectMapper;
    }

    @Override
    public ModelGroup insertGroup(NewModelGroup group) {
        ModelGroupRecord record = dsl.insertInto(MODEL_GROUP)
                .set(MODEL_GROUP.NAME, group.name())
                .set(MODEL_GROUP.DESCRIPTION, group.description())
                .set(MODEL_GROUP.ROUTING_STRATEGY, JooqSupport.wire(group.routingStrategy()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("model_group insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<ModelGroup> findGroupById(UUID id) {
        return dsl.selectFrom(MODEL_GROUP)
                .where(MODEL_GROUP.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<ModelGroup> findGroupByName(String name) {
        return dsl.selectFrom(MODEL_GROUP)
                .where(MODEL_GROUP.NAME.eq(name))
                .fetchOptional(this::map);
    }

    @Override
    public List<ModelGroup> listGroups() {
        return dsl.selectFrom(MODEL_GROUP)
                .orderBy(MODEL_GROUP.NAME, MODEL_GROUP.ID)
                .fetch(this::map);
    }

    @Override
    public ModelGroup updateGroup(ModelGroup group) {
        ModelGroupRecord record = dsl.update(MODEL_GROUP)
                .set(MODEL_GROUP.NAME, group.name())
                .set(MODEL_GROUP.DESCRIPTION, group.description())
                .set(MODEL_GROUP.ROUTING_STRATEGY, JooqSupport.wire(group.routingStrategy()))
                .set(MODEL_GROUP.STATUS, JooqSupport.wire(group.status()))
                .set(MODEL_GROUP.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(MODEL_GROUP.ID.eq(group.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("model group not found: " + group.id());
        }
        return map(record);
    }

    @Override
    public DownstreamModel insertDownstream(NewDownstreamModel model) {
        DownstreamModelRecord record = dsl.insertInto(DOWNSTREAM_MODEL)
                .set(DOWNSTREAM_MODEL.MODEL_GROUP_ID, model.modelGroupId())
                .set(DOWNSTREAM_MODEL.NAME, model.name())
                .set(DOWNSTREAM_MODEL.DISPLAY_NAME, model.displayName())
                .set(DOWNSTREAM_MODEL.CAPABILITIES_JSON,
                        JooqSupport.toJson(model.capabilities().value(), objectMapper))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("downstream_model insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<DownstreamModel> findDownstreamById(UUID id) {
        return dsl.selectFrom(DOWNSTREAM_MODEL)
                .where(DOWNSTREAM_MODEL.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<DownstreamModel> findDownstreamByName(String name) {
        return dsl.selectFrom(DOWNSTREAM_MODEL)
                .where(DOWNSTREAM_MODEL.NAME.eq(name))
                .fetchOptional(this::map);
    }

    @Override
    public List<DownstreamModel> listDownstreamByGroup(UUID modelGroupId) {
        return dsl.selectFrom(DOWNSTREAM_MODEL)
                .where(DOWNSTREAM_MODEL.MODEL_GROUP_ID.eq(modelGroupId))
                .orderBy(DOWNSTREAM_MODEL.NAME, DOWNSTREAM_MODEL.ID)
                .fetch(this::map);
    }

    @Override
    public DownstreamModel updateDownstream(DownstreamModel model) {
        DownstreamModelRecord record = dsl.update(DOWNSTREAM_MODEL)
                .set(DOWNSTREAM_MODEL.NAME, model.name())
                .set(DOWNSTREAM_MODEL.DISPLAY_NAME, model.displayName())
                .set(DOWNSTREAM_MODEL.CAPABILITIES_JSON,
                        JooqSupport.toJson(model.capabilities().value(), objectMapper))
                .set(DOWNSTREAM_MODEL.STATUS, JooqSupport.wire(model.status()))
                .set(DOWNSTREAM_MODEL.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(DOWNSTREAM_MODEL.ID.eq(model.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("downstream model not found: " + model.id());
        }
        return map(record);
    }

    @Override
    public Route insertRoute(NewRoute route) {
        RouteRecord record = dsl.insertInto(ROUTE)
                .set(ROUTE.DOWNSTREAM_MODEL_ID, route.downstreamModelId())
                .set(ROUTE.PROVIDER_MODEL_ID, route.providerModelId())
                .set(ROUTE.PRIORITY, route.priority())
                .set(ROUTE.WEIGHT, route.weight())
                .set(ROUTE.MAX_CONCURRENCY, route.maxConcurrency())
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("route insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<Route> findRouteById(UUID id) {
        return dsl.selectFrom(ROUTE)
                .where(ROUTE.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public List<Route> listRoutes(UUID downstreamModelId) {
        return dsl.selectFrom(ROUTE)
                .where(ROUTE.DOWNSTREAM_MODEL_ID.eq(downstreamModelId))
                .orderBy(ROUTE.PRIORITY, ROUTE.ID)
                .fetch(this::map);
    }

    @Override
    public Route updateRoute(Route route) {
        RouteRecord record = dsl.update(ROUTE)
                .set(ROUTE.PRIORITY, route.priority())
                .set(ROUTE.WEIGHT, route.weight())
                .set(ROUTE.MAX_CONCURRENCY, route.maxConcurrency())
                .set(ROUTE.STATUS, JooqSupport.wire(route.status()))
                .set(ROUTE.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(ROUTE.ID.eq(route.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("route not found: " + route.id());
        }
        return map(record);
    }

    private ModelGroup map(ModelGroupRecord record) {
        return new ModelGroup(
                record.getId(),
                record.getName(),
                record.getDescription(),
                JooqSupport.wire(RoutingStrategy.class, record.getRoutingStrategy()),
                JooqSupport.wire(CatalogStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }

    private DownstreamModel map(DownstreamModelRecord record) {
        JsonObject capabilities = JooqSupport.fromJson(record.getCapabilitiesJson(), objectMapper);
        return new DownstreamModel(
                record.getId(),
                record.getModelGroupId(),
                record.getName(),
                record.getDisplayName(),
                new ModelCapabilities(capabilities == null ? JsonObject.empty() : capabilities),
                JooqSupport.wire(CatalogStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }

    private Route map(RouteRecord record) {
        return new Route(
                record.getId(),
                record.getDownstreamModelId(),
                record.getProviderModelId(),
                record.getPriority(),
                record.getWeight(),
                record.getMaxConcurrency(),
                JooqSupport.wire(CatalogStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }
}
