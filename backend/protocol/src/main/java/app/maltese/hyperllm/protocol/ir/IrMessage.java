package app.maltese.hyperllm.protocol.ir;

import java.util.List;

/**
 * A canonical IR message with an ordered, indivisible content sequence.
 *
 * <p>User content may begin with tool results followed by ordinary content.
 * TOOL represents a result-only fragment from protocols with a separate tool
 * role. Adapters must preserve mixed user messages rather than split them.</p>
 */
public record IrMessage(IrRole role, List<IrContentBlock> content) {

    public IrMessage {
        if (role == null) {
            throw new IllegalArgumentException("role must not be null");
        }
        if (content == null) {
            throw new IllegalArgumentException("content must not be null");
        }
        content = List.copyOf(content);
        boolean ordinaryContent = false;
        if (role == IrRole.TOOL && content.isEmpty()) {
            throw new IllegalArgumentException("tool messages require tool_result blocks");
        }
        for (IrContentBlock block : content) {
            if (block instanceof IrContentBlock.ToolResultBlock) {
                if (role != IrRole.USER && role != IrRole.TOOL) {
                    throw new IllegalArgumentException("tool_result requires a user or tool message");
                }
                if (ordinaryContent) {
                    throw new IllegalArgumentException("tool_result blocks must precede user content");
                }
            } else {
                if (role == IrRole.TOOL) {
                    throw new IllegalArgumentException("tool messages require tool_result blocks");
                }
                ordinaryContent = true;
            }
        }
    }

    public static IrMessage text(IrRole role, String text) {
        return new IrMessage(role, List.of(new IrContentBlock.TextBlock(text)));
    }
}
