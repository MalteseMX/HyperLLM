package app.maltese.hyperllm.admin.security;

import app.maltese.hyperllm.admin.auth.AdminAuthService;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.http.HttpHeaders;
import org.springframework.web.servlet.HandlerInterceptor;

public class AdminSessionAuthInterceptor implements HandlerInterceptor {

    private final AdminAuthService auth;

    public AdminSessionAuthInterceptor(AdminAuthService auth) {
        this.auth = auth;
    }

    @Override
    public boolean preHandle(
            HttpServletRequest request,
            HttpServletResponse response,
            Object handler
    ) {
        if (request.getAttribute(AdminPrincipal.ATTRIBUTE) != null) {
            return true;
        }
        String authorization = request.getHeader(HttpHeaders.AUTHORIZATION);
        if (authorization == null || !authorization.startsWith("Bearer ")) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "missing access token");
        }
        AdminPrincipal principal = auth.authenticate(
                authorization.substring("Bearer ".length()).trim());
        request.setAttribute(AdminPrincipal.ATTRIBUTE, principal);
        return true;
    }
}
