package app.maltese.hyperllm.protocol.capability;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import org.junit.jupiter.api.Test;

import java.util.Map;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class CapabilityRegistryTest {

    private final CapabilityRegistry registry = CapabilityRegistry.defaults();

    @Test
    void textAndStreamingAreAvailableOnAllProtocols() {
        for (Protocol protocol : Protocol.values()) {
            assertThat(registry.supports(protocol, Capability.TEXT)).isTrue();
            assertThat(registry.supports(protocol, Capability.STREAMING)).isTrue();
        }
    }

    @Test
    void responsesOnlyFeaturesAreGated() {
        assertThat(registry.supports(
                Protocol.OPENAI_RESPONSES, Capability.STATE_PREVIOUS_RESPONSE_ID)).isTrue();
        assertThat(registry.supports(
                Protocol.OPENAI_CHAT, Capability.STATE_PREVIOUS_RESPONSE_ID)).isFalse();

        assertThatThrownBy(() -> registry.require(
                Protocol.OPENAI_CHAT,
                Capability.STATE_PREVIOUS_RESPONSE_ID,
                "request"))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("STATE_PREVIOUS_RESPONSE_ID");
    }

    @Test
    void anthropicRejectsRefusalContentBlock() {
        assertThat(registry.supports(Protocol.ANTHROPIC_MESSAGES, Capability.REFUSAL)).isFalse();
    }

    @Test
    void capabilitiesAreImmutable() {
        assertThatThrownBy(() -> registry.capabilities(Protocol.OPENAI_CHAT)
                .add(Capability.FILE))
                .isInstanceOf(UnsupportedOperationException.class);
    }

    @Test
    void modelCapabilitiesNarrowProtocolCapabilities() {
        CapabilityRegistry custom = new CapabilityRegistry(
                Map.of(Protocol.OPENAI_CHAT, Set.of(Capability.TEXT, Capability.IMAGE)),
                Map.of("text-only", Set.of(Capability.TEXT)));

        assertThat(custom.supports(Protocol.OPENAI_CHAT, "text-only", Capability.TEXT))
                .isTrue();
        assertThat(custom.supports(Protocol.OPENAI_CHAT, "text-only", Capability.IMAGE))
                .isFalse();
        assertThat(custom.capabilities(Protocol.OPENAI_CHAT, "text-only"))
                .containsExactly(Capability.TEXT);

        assertThatThrownBy(() -> custom.require(
                Protocol.OPENAI_CHAT, "text-only", Capability.IMAGE, "request"))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("does not support IMAGE");
    }
}
