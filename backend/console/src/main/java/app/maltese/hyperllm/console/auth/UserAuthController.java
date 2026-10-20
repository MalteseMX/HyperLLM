package app.maltese.hyperllm.console.auth;

import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.console.web.ConsoleResponses;
import app.maltese.hyperllm.console.response.ApiResponse;
import jakarta.validation.Valid;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/v1/console/auth")
public class UserAuthController {

    private final UserAuthService service;

    public UserAuthController(UserAuthService service) {
        this.service = service;
    }

    @PostMapping("/login")
    public ResponseEntity<ApiResponse<AuthDtos.TokenResponse>> login(
            @Valid @RequestBody AuthDtos.LoginRequest request
    ) {
        return ConsoleResponses.ok(service.login(request));
    }

    @PostMapping("/refresh")
    public ResponseEntity<ApiResponse<AuthDtos.TokenResponse>> refresh(
            @Valid @RequestBody AuthDtos.RefreshRequest request
    ) {
        return ConsoleResponses.ok(service.refresh(request));
    }

    @PostMapping("/logout")
    public ResponseEntity<Void> logout(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization
    ) {
        service.logout(bearer(authorization));
        return ConsoleResponses.noContent();
    }

    @PostMapping("/totp/setup")
    public ResponseEntity<ApiResponse<AuthDtos.TotpSetupResponse>> setupTotp(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization
    ) {
        return ConsoleResponses.ok(service.setupTotp(principal(authorization)));
    }

    @PostMapping("/totp/confirm")
    public ResponseEntity<ApiResponse<AuthDtos.RecoveryCodesResponse>> confirmTotp(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization,
            @Valid @RequestBody AuthDtos.TotpConfirmRequest request
    ) {
        return ConsoleResponses.ok(service.confirmTotp(principal(authorization), request));
    }

    @PostMapping("/recovery-codes")
    public ResponseEntity<ApiResponse<AuthDtos.RecoveryCodesResponse>> recoveryCodes(
            @RequestHeader(name = HttpHeaders.AUTHORIZATION, required = false) String authorization
    ) {
        return ConsoleResponses.ok(service.regenerateRecoveryCodes(principal(authorization)));
    }

    private UserPrincipal principal(String authorization) {
        return service.authenticate(bearer(authorization));
    }

    private static String bearer(String authorization) {
        if (authorization == null || !authorization.startsWith("Bearer ")) {
            throw new ApiException(ErrorCode.UNAUTHENTICATED, "missing access token");
        }
        return authorization.substring("Bearer ".length()).trim();
    }
}
