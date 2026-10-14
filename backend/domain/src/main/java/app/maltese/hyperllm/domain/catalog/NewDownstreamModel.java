package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;

import java.util.UUID;

public record NewDownstreamModel(
        UUID modelGroupId,
        String name,
        String displayName,
        ModelCapabilities capabilities
) {

    public NewDownstreamModel {
        modelGroupId = DomainPreconditions.requireNonNull(modelGroupId, "modelGroupId");
        name = DomainPreconditions.requireNonBlank(name, "name");
        displayName = DomainPreconditions.optionalNonBlank(displayName, "displayName");
        capabilities = capabilities == null ? ModelCapabilities.empty() : capabilities;
    }
}
