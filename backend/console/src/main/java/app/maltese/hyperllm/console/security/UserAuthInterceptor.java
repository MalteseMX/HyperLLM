package app.maltese.hyperllm.console.security;

import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import app.maltese.hyperllm.domain.account.UserAccountStatus;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.web.servlet.HandlerInterceptor;
import java.util.UUID;

/**
 * Local-profile authentication. Production must replace this with OIDC or a
 * session-backed resolver.
 */
public class UserAuthInterceptor implements HandlerInterceptor {

    private final UserAccountRepository users;

    public UserAuthInterceptor(UserAccountRepository users) {
        this.users = users;
    }

    @Override
    public boolean preHandle(
            HttpServletRequest request,
            HttpServletResponse response,
            Object handler
    ) {
        String rawId = request.getHeader(UserPrincipal.HEADER);
        if (rawId == null || rawId.isBlank()) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "missing X-User-Id header");
        }

        UUID userId;
        try {
            userId = UUID.fromString(rawId.trim());
        } catch (IllegalArgumentException e) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "invalid X-User-Id header");
        }

        UserAccount user = users.findById(userId)
                .filter(account -> account.status() == UserAccountStatus.ACTIVE)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.UNAUTHENTICATED, "active user account not found"));
        request.setAttribute(
                UserPrincipal.ATTRIBUTE,
                new UserPrincipal(user.id(), user.email()));
        return true;
    }
}
