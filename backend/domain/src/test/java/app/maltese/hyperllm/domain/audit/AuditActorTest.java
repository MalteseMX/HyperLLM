package app.maltese.hyperllm.domain.audit;

import org.junit.jupiter.api.Test;

import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThatThrownBy;

class AuditActorTest {

    @Test
    void adminActorRequiresAdminId() {
        assertThatThrownBy(() -> new AuditActor.Admin(null))
                .isInstanceOf(NullPointerException.class);
    }

    @Test
    void userActorRequiresUserId() {
        assertThatThrownBy(() -> new AuditActor.User(null))
                .isInstanceOf(NullPointerException.class);
    }

    @Test
    void platformActorHasNoIdentity() {
        new AuditActor.Platform();
    }
}
