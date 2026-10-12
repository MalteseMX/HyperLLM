package app.maltese.hyperllm.protocol.capability;

import app.maltese.hyperllm.protocol.error.ProtocolException;

import java.util.EnumMap;
import java.util.EnumSet;
import java.util.Map;
import java.util.Set;

/**
 * Protocol capability registry.
 *
 * <p>The gateway checks capabilities before calling an upstream. An adapter
 * must not silently downgrade or drop a feature that this registry marks as
 * unsupported.</p>
 */
public final class CapabilityRegistry {

    private final Map<Protocol, Set<Capability>> capabilities;
    private final Map<String, Set<Capability>> modelCapabilities;

    public CapabilityRegistry(Map<Protocol, Set<Capability>> capabilities) {
        this(capabilities, Map.of());
    }

    public CapabilityRegistry(
            Map<Protocol, Set<Capability>> capabilities,
            Map<String, Set<Capability>> modelCapabilities
    ) {
        if (capabilities == null || modelCapabilities == null) {
            throw new IllegalArgumentException("capabilities must not be null");
        }
        EnumMap<Protocol, Set<Capability>> copy = new EnumMap<>(Protocol.class);
        for (Protocol protocol : Protocol.values()) {
            Set<Capability> supported = capabilities.getOrDefault(protocol, Set.of());
            copy.put(protocol, Set.copyOf(supported));
        }
        this.capabilities = Map.copyOf(copy);
        this.modelCapabilities = Map.copyOf(modelCapabilities);
    }

    public static CapabilityRegistry defaults() {
        Map<Protocol, Set<Capability>> defaults = new EnumMap<>(Protocol.class);

        defaults.put(Protocol.OPENAI_CHAT, EnumSet.of(
                Capability.TEXT,
                Capability.IMAGE,
                Capability.TOOL_CALL,
                Capability.TOOL_RESULT,
                Capability.REFUSAL,
                Capability.STREAMING,
                Capability.USAGE,
                Capability.PARALLEL_TOOL_CALLS,
                Capability.TOOL_CHOICE_REQUIRED,
                Capability.DEVELOPER_ROLE));

        defaults.put(Protocol.OPENAI_RESPONSES, EnumSet.of(
                Capability.TEXT,
                Capability.IMAGE,
                Capability.FILE,
                Capability.TOOL_CALL,
                Capability.TOOL_RESULT,
                Capability.THINKING,
                Capability.REFUSAL,
                Capability.STREAMING,
                Capability.USAGE,
                Capability.PARALLEL_TOOL_CALLS,
                Capability.TOOL_CHOICE_REQUIRED,
                Capability.DEVELOPER_ROLE,
                Capability.STATE_PREVIOUS_RESPONSE_ID,
                Capability.STATE_STORE,
                Capability.STATE_BACKGROUND));

        defaults.put(Protocol.ANTHROPIC_MESSAGES, EnumSet.of(
                Capability.TEXT,
                Capability.IMAGE,
                Capability.FILE,
                Capability.TOOL_CALL,
                Capability.TOOL_RESULT,
                Capability.THINKING,
                Capability.STREAMING,
                Capability.USAGE,
                Capability.PARALLEL_TOOL_CALLS,
                Capability.TOOL_CHOICE_REQUIRED));

        return new CapabilityRegistry(defaults);
    }

    public boolean supports(Protocol protocol, Capability capability) {
        return capabilities.getOrDefault(protocol, Set.of()).contains(capability);
    }

    public boolean supports(Protocol protocol, String model, Capability capability) {
        if (!supports(protocol, capability)) {
            return false;
        }
        Set<Capability> modelSupported = modelCapabilities.get(model);
        return modelSupported == null || modelSupported.contains(capability);
    }

    public Set<Capability> capabilities(Protocol protocol) {
        return capabilities.getOrDefault(protocol, Set.of());
    }

    public Set<Capability> capabilities(Protocol protocol, String model) {
        Set<Capability> protocolSupported = capabilities.getOrDefault(protocol, Set.of());
        Set<Capability> modelSupported = modelCapabilities.get(model);
        if (modelSupported == null) {
            return protocolSupported;
        }
        return protocolSupported.stream()
                .filter(modelSupported::contains)
                .collect(java.util.stream.Collectors.toUnmodifiableSet());
    }

    public void require(Protocol protocol, Capability capability, String context) {
        if (!supports(protocol, capability)) {
            throw ProtocolException.invalidRequest(
                    "protocol " + protocol + " does not support " + capability
                            + " for " + context);
        }
    }

    public void require(
            Protocol protocol,
            String model,
            Capability capability,
            String context
    ) {
        if (!supports(protocol, model, capability)) {
            throw ProtocolException.invalidRequest(
                    "protocol " + protocol + " model " + model
                            + " does not support " + capability + " for " + context);
        }
    }
}
