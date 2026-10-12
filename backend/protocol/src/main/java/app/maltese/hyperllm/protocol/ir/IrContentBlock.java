package app.maltese.hyperllm.protocol.ir;

/**
 * A single content block in a canonical IR message.
 */
public sealed interface IrContentBlock permits IrContentBlock.TextBlock {

    IrContentType type();

    record TextBlock(String text) implements IrContentBlock {

        public TextBlock {
            if (text == null) {
                throw new IllegalArgumentException("text must not be null");
            }
        }

        @Override
        public IrContentType type() {
            return IrContentType.TEXT;
        }
    }
}
