package app.maltese.hyperllm.console.catalog;

import java.util.Map;
import java.util.UUID;

public final class CatalogDtos {

    private CatalogDtos() {
    }

    public record ModelResponse(
            UUID id,
            UUID modelGroupId,
            String modelGroup,
            String name,
            String displayName,
            Map<String, Object> capabilities,
            String status
    ) {
    }
}
