package app.maltese.hyperllm.console.auth;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

import java.time.Instant;
import java.util.List;

public final class AuthDtos {

    private AuthDtos() {
    }

    public record LoginRequest(
            @NotBlank @Size(max = 320) String email,
            @NotBlank @Size(max = 512) String password,
            String totpCode,
            String recoveryCode
    ) {
    }

    public record RefreshRequest(@NotBlank String refreshToken) {
    }

    public record TokenResponse(
            String tokenType,
            String accessToken,
            Instant accessExpiresAt,
            String refreshToken,
            Instant refreshExpiresAt
    ) {
    }

    public record TotpSetupResponse(String secret, String otpauthUri) {
    }

    public record TotpConfirmRequest(@NotBlank String code) {
    }

    public record RecoveryCodesResponse(List<String> codes) {
    }
}
