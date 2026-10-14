package app.maltese.hyperllm.domain.account;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Emails;

/**
 * Insert command for admin_account.
 */
public record NewAdminAccount(String email, String displayName, String role) {

    public NewAdminAccount {
        email = Emails.normalize(email);
        displayName = DomainPreconditions.optionalNonBlank(displayName, "displayName");
        role = DomainPreconditions.requireNonBlank(role, "role");
    }
}
