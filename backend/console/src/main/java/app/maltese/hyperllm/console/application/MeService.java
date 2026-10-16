package app.maltese.hyperllm.console.application;

import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.console.dto.MeDtos;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import app.maltese.hyperllm.domain.shared.JsonObject;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.Map;

@Service
public class MeService {

    private final UserAccountRepository users;
    private final AuditService audit;

    public MeService(UserAccountRepository users, AuditService audit) {
        this.users = users;
        this.audit = audit;
    }

    public MeDtos.UserResponse get(UserPrincipal principal) {
        return map(load(principal));
    }

    @Transactional
    public MeDtos.UserResponse update(UserPrincipal principal, MeDtos.UpdateMeRequest request) {
        UserAccount current = load(principal);
        UserAccount updated = new UserAccount(
                current.id(),
                current.email(),
                request.displayName() == null ? current.displayName() : request.displayName(),
                current.status(),
                current.createdAt(),
                current.updatedAt());
        UserAccount saved = users.update(updated);
        audit.record(
                principal,
                null,
                "update",
                "user_account",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    private UserAccount load(UserPrincipal principal) {
        return users.findById(principal.id())
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "user account not found"));
    }

    private static MeDtos.UserResponse map(UserAccount account) {
        return new MeDtos.UserResponse(
                account.id(),
                account.email(),
                account.displayName(),
                account.status().wireValue(),
                account.createdAt(),
                account.updatedAt());
    }

    private static JsonObject json(UserAccount account) {
        return ServiceSupport.json(Map.of(
                "id", account.id().toString(),
                "email", account.email(),
                "status", account.status().wireValue()));
    }
}
