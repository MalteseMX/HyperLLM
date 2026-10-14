package app.maltese.hyperllm.domain.catalog;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface ModelCatalogRepository {

    ModelGroup insertGroup(NewModelGroup group);

    Optional<ModelGroup> findGroupById(UUID id);

    Optional<ModelGroup> findGroupByName(String name);

    List<ModelGroup> listGroups();

    ModelGroup updateGroup(ModelGroup group);

    DownstreamModel insertDownstream(NewDownstreamModel model);

    Optional<DownstreamModel> findDownstreamById(UUID id);

    Optional<DownstreamModel> findDownstreamByName(String name);

    List<DownstreamModel> listDownstreamByGroup(UUID modelGroupId);

    DownstreamModel updateDownstream(DownstreamModel model);

    Route insertRoute(NewRoute route);

    Optional<Route> findRouteById(UUID id);

    List<Route> listRoutes(UUID downstreamModelId);

    Route updateRoute(Route route);
}
