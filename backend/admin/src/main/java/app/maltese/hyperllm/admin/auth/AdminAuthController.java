package app.maltese.hyperllm.admin.auth;

import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.web.AdminResponses;
import app.maltese.hyperllm.admin.response.ApiResponse;
import jakarta.validation.Valid;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/v1/admin/auth")
public class AdminAuthController {

    private final AdminAuthService service;

    public AdminAuthController(AdminAuthService service) {
        this.service = service;
    }

    @PostMapping("/login")
    public ResponseEntity<ApiResponse<AuthDtos.TokenResponse>> login(
            @Valid @RequestBody AuthDtos.LoginRequest request
    ) {
        return AdminResponses.ok(service.login(request));
    }

    @PostMapping("/refresh")
    public ResponseEntity<ApiResponse<AuthDtos.TokenResponse>> refresh(
            @Valid @RequestBody AuthDtos.RefreshRequest request
    ) {
        return AdminResponses.ok(service.refresh(request));
    }

    @PostMapping("/logout")
    public ResponseEntity<Void> logout(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization
    ) {
        service.logout(bearer(authorization));
        return AdminResponses.noContent();
    }

    @PostMapping("/totp/setup")
    public ResponseEntity<ApiResponse<AuthDtos.TotpSetupResponse>> setupTotp(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization
    ) {
        return AdminResponses.ok(service.setupTotp(principal(authorization)));
    }

    @PostMapping("/totp/confirm")
    public ResponseEntity<ApiResponse<AuthDtos.RecoveryCodesResponse>> confirmTotp(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization,
            @Valid @RequestBody AuthDtos.TotpConfirmRequest request
    ) {
        return AdminResponses.ok(service.confirmTotp(principal(authorization), request));
    }

    @PostMapping("/recovery-codes")
    public ResponseEntity<ApiResponse<AuthDtos.RecoveryCodesResponse>> recoveryCodes(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization
    ) {
        return AdminResponses.ok(service.regenerateRecoveryCodes(principal(authorization)));
    }

    private AdminPrincipal principal(String authorization) {
        return service.authenticate(bearer(authorization));
    }

    private static String bearer(String authorization) {
        if (authorization == null || !authorization.startsWith("Bearer ")) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "missing access token");
        }
        return authorization.substring("Bearer ".length()).trim();
    }
}
