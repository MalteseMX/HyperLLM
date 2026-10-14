package app.maltese.hyperllm.domain.account;

import app.maltese.hyperllm.domain.shared.DomainPreconditions;
import app.maltese.hyperllm.domain.shared.Emails;

/**
 * Insert command for user_account.
 */
public record NewUserAccount(String email, String displayName) {

    public NewUserAccount {
        email = Emails.normalize(email);
        displayName = DomainPreconditions.optionalNonBlank(displayName, "displayName");
    }
}
