package app.maltese.hyperllm.console.security;

import app.maltese.hyperllm.console.auth.UserAuthService;
import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.http.HttpHeaders;
import org.springframework.web.servlet.HandlerInterceptor;

public class UserSessionAuthInterceptor implements HandlerInterceptor {

    private final UserAuthService auth;

    public UserSessionAuthInterceptor(UserAuthService auth) {
        this.auth = auth;
    }

    @Override
    public boolean preHandle(
            HttpServletRequest request,
            HttpServletResponse response,
            Object handler
    ) {
        if (request.getAttribute(UserPrincipal.ATTRIBUTE) != null) {
            return true;
        }
        String authorization = request.getHeader(HttpHeaders.AUTHORIZATION);
        if (authorization == null || !authorization.startsWith("Bearer ")) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "missing access token");
        }
        UserPrincipal principal = auth.authenticate(
                authorization.substring("Bearer ".length()).trim());
        request.setAttribute(UserPrincipal.ATTRIBUTE, principal);
        return true;
    }
}
