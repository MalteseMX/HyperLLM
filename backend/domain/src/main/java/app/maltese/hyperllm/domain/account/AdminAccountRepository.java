package app.maltese.hyperllm.domain.account;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface AdminAccountRepository {

    AdminAccount insert(NewAdminAccount account);

    Optional<AdminAccount> findById(UUID id);

    Optional<AdminAccount> findByEmail(String email);

    List<AdminAccount> findAll(int limit, int offset);

    AdminAccount update(AdminAccount account);
}
