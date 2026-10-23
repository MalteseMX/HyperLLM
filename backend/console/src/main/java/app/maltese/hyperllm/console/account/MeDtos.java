package app.maltese.hyperllm.console.account;

import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.UUID;

public final class MeDtos {

    private MeDtos() {
    }

    public record UserResponse(
            UUID id,
            String email,
            String displayName,
            String status,
            boolean totpEnabled,
            Instant createdAt,
            Instant updatedAt
    ) {
    }

    public record UpdateMeRequest(@Size(max = 120) String displayName) {
    }
}
