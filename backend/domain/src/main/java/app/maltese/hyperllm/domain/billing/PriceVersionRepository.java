package app.maltese.hyperllm.domain.billing;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface PriceVersionRepository {

    PriceVersion insert(NewPriceVersion priceVersion);

    Optional<PriceVersion> findById(UUID id);

    Optional<PriceVersion> findEffective(PriceScope scope, UUID targetId, Instant at);

    List<PriceVersion> listByTarget(PriceScope scope, UUID targetId);
}
