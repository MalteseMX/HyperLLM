package app.maltese.hyperllm.domain.catalog;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface ProviderRepository {

    Provider insert(NewProvider provider);

    Optional<Provider> findById(UUID id);

    Optional<Provider> findByName(String name);

    List<Provider> findAll(int limit, int offset);

    Provider update(Provider provider);

    ProviderModel insertModel(NewProviderModel model);

    Optional<ProviderModel> findModelById(UUID id);

    List<ProviderModel> listModels(UUID providerId);

    ProviderModel updateModel(ProviderModel model);
}
