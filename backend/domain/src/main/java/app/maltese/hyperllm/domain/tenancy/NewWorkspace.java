package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;

public record NewWorkspace(String name, String slug, boolean zdrEnabled) {

    public NewWorkspace {
        name = DomainPreconditions.requireNonBlank(name, "name");
        slug = DomainPreconditions.requireNonBlank(slug, "slug");
    }

    public NewWorkspace(String name, String slug) {
        this(name, slug, false);
    }
}
