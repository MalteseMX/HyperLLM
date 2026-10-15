package app.maltese.hyperllm.common.redis;

import org.junit.jupiter.api.Test;

import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class RedisKeysTest {

    private static final UUID WORKSPACE_ID = UUID.fromString("00000000-0000-0000-0000-000000000001");
    private static final UUID REQUEST_ID = UUID.fromString("00000000-0000-0000-0000-000000000002");

    private final RedisKeys keys = RedisKeys.of("test");

    @Test
    void buildsDocumentedKeys() {
        assertThat(keys.prefix()).isEqualTo("hyperllm:test:");
        assertThat(keys.authKey("hash-1")).isEqualTo("hyperllm:test:auth:key:hash-1");
        assertThat(keys.rateKey("workspace", "ws-1", "1m"))
                .isEqualTo("hyperllm:test:rate:workspace:ws-1:1m");
        assertThat(keys.walletAvailable(WORKSPACE_ID))
                .isEqualTo("hyperllm:test:wallet:" + WORKSPACE_ID + ":available");
        assertThat(keys.hold(REQUEST_ID)).isEqualTo("hyperllm:test:hold:" + REQUEST_ID);
        assertThat(keys.configCurrent()).isEqualTo("hyperllm:test:config:snapshot:current");
        assertThat(keys.configSnapshot("7")).isEqualTo("hyperllm:test:config:snapshot:7");
    }

    @Test
    void rejectsEnvironmentWithSeparator() {
        assertThatThrownBy(() -> RedisKeys.of("prod:blue"))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsKeySegmentWithSeparator() {
        assertThatThrownBy(() -> keys.authKey("hash:1"))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
