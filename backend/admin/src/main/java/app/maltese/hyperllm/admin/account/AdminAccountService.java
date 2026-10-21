package app.maltese.hyperllm.admin.account;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.admin.auth.AdminAuthService;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.WireEnums;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.domain.account.AdminAccount;
import app.maltese.hyperllm.domain.account.AdminAccountRepository;
import app.maltese.hyperllm.domain.account.AdminAccountStatus;
import app.maltese.hyperllm.domain.account.NewAdminAccount;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Service
public class AdminAccountService {

    private final AdminAccountRepository adminAccounts;
    private final AuditService audit;
    private final AdminAuthService auth;

    public AdminAccountService(
            AdminAccountRepository adminAccounts,
            AuditService audit,
            AdminAuthService auth
    ) {
        this.adminAccounts = adminAccounts;
        this.audit = audit;
        this.auth = auth;
    }

    public PageResult<AccountDtos.AdminAccountResponse> list(PageRequest page) {
        List<AdminAccount> accounts = adminAccounts.findAll(page.limit(), page.offset());
        java.util.Set<UUID> totpEnabled = auth.totpEnabled(
                accounts.stream().map(AdminAccount::id).toList());
        List<AccountDtos.AdminAccountResponse> items = accounts.stream()
                .map(account -> map(account, totpEnabled.contains(account.id())))
                .toList();
        return PageResult.of(items, page, null);
    }

    public AccountDtos.AdminAccountResponse get(UUID id) {
        return map(load(id));
    }

    @Transactional
    public AccountDtos.AdminAccountResponse create(
            AdminPrincipal actor,
            AccountDtos.CreateAdminAccountRequest request
    ) {
        String role = request.role() == null || request.role().isBlank()
                ? "admin"
                : request.role().trim();
        AdminAccount account = adminAccounts.insert(
                new NewAdminAccount(request.email(), request.displayName(), role));
        if (request.password() != null && !request.password().isBlank()) {
            auth.createCredential(account.id(), request.password());
        }
        audit.record(
                actor,
                null,
                "create",
                "admin_account",
                account.id().toString(),
                null,
                json(account));
        return map(account);
    }

    @Transactional
    public AccountDtos.AdminAccountResponse update(
            AdminPrincipal actor,
            UUID id,
            AccountDtos.UpdateAdminAccountRequest request
    ) {
        AdminAccount current = load(id);
        AdminAccount updated = new AdminAccount(
                current.id(),
                request.email() == null ? current.email() : request.email(),
                request.displayName() == null ? current.displayName() : request.displayName(),
                request.role() == null ? current.role() : request.role(),
                request.status() == null
                        ? current.status()
                        : WireEnums.fromWire(
                                AdminAccountStatus.class, request.status()),
                current.createdAt(),
                current.updatedAt());
        AdminAccount saved = adminAccounts.update(updated);
        audit.record(
                actor,
                null,
                "update",
                "admin_account",
                saved.id().toString(),
                json(current),
                json(saved));
        return map(saved);
    }

    private AdminAccount load(UUID id) {
        return adminAccounts.findById(id)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "admin account not found"));
    }

    AccountDtos.AdminAccountResponse map(AdminAccount account) {
        return map(account, auth.totpEnabled(account.id()));
    }

    private static AccountDtos.AdminAccountResponse map(
            AdminAccount account,
            boolean totpEnabled
    ) {
        return new AccountDtos.AdminAccountResponse(
                account.id(),
                account.email(),
                account.displayName(),
                account.role(),
                account.status().wireValue(),
                totpEnabled,
                account.createdAt(),
                account.updatedAt());
    }

    private static app.maltese.hyperllm.domain.shared.JsonObject json(AdminAccount account) {
        return JsonObject.of(Map.of(
                "id", account.id().toString(),
                "email", account.email(),
                "role", account.role(),
                "status", account.status().wireValue()));
    }
}
