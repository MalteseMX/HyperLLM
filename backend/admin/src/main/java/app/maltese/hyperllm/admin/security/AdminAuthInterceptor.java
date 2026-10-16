package app.maltese.hyperllm.admin.security;

import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.domain.account.AdminAccount;
import app.maltese.hyperllm.domain.account.AdminAccountRepository;
import app.maltese.hyperllm.domain.account.AdminAccountStatus;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.web.servlet.HandlerInterceptor;

import java.util.UUID;

/**
 * Local-profile authentication. Production must replace this with OIDC or a
 * session-backed resolver.
 */
public class AdminAuthInterceptor implements HandlerInterceptor {

    private final AdminAccountRepository adminAccounts;

    public AdminAuthInterceptor(AdminAccountRepository adminAccounts) {
        this.adminAccounts = adminAccounts;
    }

    @Override
    public boolean preHandle(
            HttpServletRequest request,
            HttpServletResponse response,
            Object handler
    ) {
        String rawId = request.getHeader(AdminPrincipal.HEADER);
        if (rawId == null || rawId.isBlank()) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "missing X-Admin-Id header");
        }

        UUID adminId;
        try {
            adminId = UUID.fromString(rawId.trim());
        } catch (IllegalArgumentException e) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "invalid X-Admin-Id header");
        }

        AdminAccount admin = adminAccounts.findById(adminId)
                .filter(account -> account.status() == AdminAccountStatus.ACTIVE)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.UNAUTHENTICATED, "active admin account not found"));
        request.setAttribute(
                AdminPrincipal.ATTRIBUTE,
                new AdminPrincipal(admin.id(), admin.email(), admin.role()));
        return true;
    }
}
