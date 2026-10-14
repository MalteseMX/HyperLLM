package app.maltese.hyperllm.domain.account;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface UserAccountRepository {

    UserAccount insert(NewUserAccount account);

    Optional<UserAccount> findById(UUID id);

    Optional<UserAccount> findByEmail(String email);

    List<UserAccount> findAll(int limit, int offset);

    UserAccount update(UserAccount account);
}
