package app.maltese.hyperllm.admin.account;

import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.UUID;

public final class AccountDtos {

    private AccountDtos() {
    }

    public record AdminAccountResponse(
            UUID id,
            String email,
            String displayName,
            String role,
            String status,
            boolean totpEnabled,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateAdminAccountRequest(
            @NotBlank @Email @Size(max = 320) String email,
            @Size(max = 120) String displayName,
            @Size(max = 40) String role,
            @Size(min = 12, max = 512) String password
    ) {
    }

    public record UpdateAdminAccountRequest(
            @Email @Size(max = 320) String email,
            @Size(max = 120) String displayName,
            @Size(max = 40) String role,
            @Pattern(regexp = "active|suspended|closed") String status
    ) {
    }

    public record UserAccountResponse(
            UUID id,
            String email,
            String displayName,
            String status,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record CreateUserAccountRequest(
            @NotBlank @Email @Size(max = 320) String email,
            @Size(max = 120) String displayName,
            @Size(min = 12, max = 512) String password
    ) {
    }

    public record UpdateUserAccountRequest(
            @Email @Size(max = 320) String email,
            @Size(max = 120) String displayName,
            @Pattern(regexp = "active|suspended|closed") String status
    ) {
    }
}
