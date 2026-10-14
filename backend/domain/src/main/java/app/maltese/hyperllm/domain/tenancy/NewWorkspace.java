package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

public record NewWorkspace(String name, String slug) {

    public NewWorkspace {
        name = DomainPreconditions.requireNonBlank(name, "name");
        slug = DomainPreconditions.requireNonBlank(slug, "slug");
    }
}
