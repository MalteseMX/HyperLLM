package app.maltese.hyperllm.domain.catalog;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;

import java.util.UUID;

public record NewProviderModel(
        UUID providerId,
        String upstreamModel,
        UpstreamProtocol protocol,
        ModelCapabilities capabilities
) {

    public NewProviderModel {
        providerId = DomainPreconditions.requireNonNull(providerId, "providerId");
        upstreamModel = DomainPreconditions.requireNonBlank(upstreamModel, "upstreamModel");
        protocol = DomainPreconditions.requireNonNull(protocol, "protocol");
        capabilities = capabilities == null ? ModelCapabilities.empty() : capabilities;
    }
}
