package app.maltese.hyperllm.domain.apikey;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface ApiKeyRepository {

    ApiKey insert(NewApiKey apiKey);

    Optional<ApiKey> findById(UUID id);

    Optional<ApiKey> findByKeyHash(String keyHash);

    List<ApiKey> listByProject(UUID projectId);

    ApiKey update(ApiKey apiKey);
}
