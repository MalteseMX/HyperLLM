package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

import java.util.UUID;

public record NewProject(UUID workspaceId, String name, String slug) {

    public NewProject {
        workspaceId = DomainPreconditions.requireNonNull(workspaceId, "workspaceId");
        name = DomainPreconditions.requireNonBlank(name, "name");
        slug = DomainPreconditions.requireNonBlank(slug, "slug");
    }
}
