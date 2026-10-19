package app.maltese.hyperllm.gateway.routing;

import app.maltese.hyperllm.protocol.capability.Capability;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrToolChoice;

import java.util.EnumSet;
import java.util.Set;

public record RequestFeatures(Set<Capability> required) {

    public RequestFeatures {
        required = Set.copyOf(required);
    }

    public static RequestFeatures from(IrRequest request) {
        EnumSet<Capability> features = EnumSet.of(Capability.TEXT);
        if (request.stream()) {
            features.add(Capability.STREAMING);
        }
        if (request.includeUsage()) {
            features.add(Capability.USAGE);
        }
        if (Boolean.TRUE.equals(request.parallelToolCalls())) {
            features.add(Capability.PARALLEL_TOOL_CALLS);
        }
        if (request.toolChoice() instanceof IrToolChoice.Required) {
            features.add(Capability.TOOL_CHOICE_REQUIRED);
        }
        if (!request.tools().isEmpty()) {
            features.add(Capability.TOOL_CALL);
        }
        request.messages().forEach(message -> message.content().forEach(block ->
                features.addAll(blockFeatures(block))));

        if (request.state().previousResponseId() != null) {
            features.add(Capability.STATE_PREVIOUS_RESPONSE_ID);
        }
        if (request.state().store() != null) {
            features.add(Capability.STATE_STORE);
        }
        if (request.state().background() != null) {
            features.add(Capability.STATE_BACKGROUND);
        }
        return new RequestFeatures(features);
    }

    private static Set<Capability> blockFeatures(IrContentBlock block) {
        EnumSet<Capability> features = EnumSet.noneOf(Capability.class);
        switch (block) {
            case IrContentBlock.TextBlock ignored -> {
            }
            case IrContentBlock.ImageBlock ignored -> features.add(Capability.IMAGE);
            case IrContentBlock.FileBlock ignored -> features.add(Capability.FILE);
            case IrContentBlock.ToolCallBlock ignored -> features.add(Capability.TOOL_CALL);
            case IrContentBlock.ToolResultBlock result -> {
                features.add(Capability.TOOL_RESULT);
                result.content().forEach(nested ->
                        features.addAll(blockFeatures(nested)));
            }
            case IrContentBlock.ThinkingBlock ignored -> features.add(Capability.THINKING);
            case IrContentBlock.RefusalBlock ignored -> features.add(Capability.REFUSAL);
        }
        return features;
    }
}
