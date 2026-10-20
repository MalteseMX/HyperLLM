package app.maltese.hyperllm.admin.account;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.admin.auth.UserCredentialWriter;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.domain.account.NewUserAccount;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import app.maltese.hyperllm.domain.account.UserAccountStatus;
import app.maltese.hyperllm.domain.shared.JsonObject;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class UserAccountService {

    private final UserAccountRepository userAccounts;
    private final AuditService audit;
    private final UserCredentialWriter credentials;

    public UserAccountService(
            UserAccountRepository userAccounts,
            AuditService audit,
            UserCredentialWriter credentials
    ) {
        this.userAccounts = userAccounts;
        this.audit = audit;
        this.credentials = credentials;
    }

    public PageResult<AccountDtos.UserAccountResponse> list(PageRequest page) {
        List<AccountDtos.UserAccountResponse> items = userAccounts
                .findAll(page.limit(), page.offset())
                .stream()
                .map(UserAccountService::map)
                .toList();
        return PageResult.of(items, page, null);
    }

    public AccountDtos.UserAccountResponse get(UUID id) {
        return map(load(id));
    }

    @Transactional
    public AccountDtos.UserAccountResponse create(
            AdminPrincipal actor,
            AccountDtos.CreateUserAccountRequest request
    ) {
        UserAccount account = userAccounts.insert(
                new NewUserAccount(request.email(), request.displayName()));
        if (request.password() != null && !request.password().isBlank()) {
            credentials.create(account.id(), request.password());
        }
        audit.record(
                actor,
                null,
                "create",
                "user_account",
                account.id().toString(),
                null,
                json(account));
        return map(account);
    }

    @Transactional
    public AccountDtos.UserAccountResponse update(
            AdminPrincipal actor,
            UUID id,
            AccountDtos.UpdateUserAccountRequest request
    ) {
        UserAccount current = load(id);
        UserAccount updated = new UserAccount(
                current.id(),
                request.email() == null ? current.email() : request.email(),
                request.displayName() == null ? current.displayName() : request.displayName(),
                request.status() == null
                        ? current.status()
                        : WireEnums.fromWire(
                                UserAccountStatus.class, request.status()),
                current.createdAt(),
                current.updatedAt());
        UserAccount saved = userAccounts.update(updated);
        audit.record(
                actor,
                null,
                "update",
                "user_account",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    private UserAccount load(UUID id) {
        return userAccounts.findById(id)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "user account not found"));
    }

    static AccountDtos.UserAccountResponse map(UserAccount account) {
        return new AccountDtos.UserAccountResponse(
                account.id(),
                account.email(),
                account.displayName(),
                account.status().wireValue(),
                account.createdAt(),
                account.updatedAt());
    }

    private static JsonObject json(UserAccount account) {
        return JsonObject.of(Map.of(
                "id", account.id().toString(),
                "email", account.email(),
                "status", account.status().wireValue()));
    }
}
