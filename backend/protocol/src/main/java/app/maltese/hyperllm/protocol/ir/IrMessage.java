package app.maltese.hyperllm.protocol.ir;

import java.util.List;

/**
 * A canonical IR message.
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
    }

    public static IrMessage text(IrRole role, String text) {
        return new IrMessage(role, List.of(new IrContentBlock.TextBlock(text)));
    }
}
