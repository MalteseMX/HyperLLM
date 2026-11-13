package app.maltese.hyperllm.protocol.ir;

import app.maltese.hyperllm.protocol.json.JsonText;
import tools.jackson.databind.JsonNode;

import java.util.List;
import java.util.Set;

/**
 * A single content block in a canonical IR message.
 */
public sealed interface IrContentBlock permits
        IrContentBlock.TextBlock,
        IrContentBlock.ImageBlock,
        IrContentBlock.FileBlock,
        IrContentBlock.ToolCallBlock,
        IrContentBlock.ToolResultBlock,
        IrContentBlock.ThinkingBlock,
        IrContentBlock.RefusalBlock {

    IrContentType type();

    final class TextBlock implements IrContentBlock {

        private final JsonText value;

        public TextBlock(String text) {
            if (text == null) {
                throw new IllegalArgumentException("text must not be null");
            }
            this.value = JsonText.of(text);
        }

        public TextBlock(JsonText value) {
            if (value == null) {
                throw new IllegalArgumentException("text must not be null");
            }
            this.value = value;
        }

        public String text() {
            return value.asString();
        }

        public JsonText jsonText() {
            return value;
        }

        @Override
        public IrContentType type() {
            return IrContentType.TEXT;
        }

        @Override
        public boolean equals(Object other) {
            if (this == other) {
                return true;
            }
            return other instanceof TextBlock that && text().equals(that.text());
        }

        @Override
        public int hashCode() {
            return text().hashCode();
        }

        @Override
        public String toString() {
            return "TextBlock[text=" + text() + "]";
        }
    }

    record ImageBlock(IrMediaSource source, String detail) implements IrContentBlock {

        public ImageBlock {
            if (source == null) {
                throw new IllegalArgumentException("source must not be null");
            }
        }

        @Override
        public IrContentType type() {
            return IrContentType.IMAGE;
        }
    }

    record FileBlock(IrMediaSource source, String filename) implements IrContentBlock {

        public FileBlock {
            if (source == null) {
                throw new IllegalArgumentException("source must not be null");
            }
        }

        @Override
        public IrContentType type() {
            return IrContentType.FILE;
        }
    }

    record ToolCallBlock(String id, String name, JsonNode arguments) implements IrContentBlock {

        public ToolCallBlock {
            if (id == null || id.isBlank()) {
                throw new IllegalArgumentException("id must not be blank");
            }
            if (name == null || name.isBlank()) {
                throw new IllegalArgumentException("name must not be blank");
            }
            if (arguments == null) {
                throw new IllegalArgumentException("arguments must not be null");
            }
        }

        @Override
        public IrContentType type() {
            return IrContentType.TOOL_CALL;
        }
    }

    record ToolResultBlock(
            String toolCallId,
            List<IrContentBlock> content,
            boolean error
    ) implements IrContentBlock {

        private static final Set<IrContentType> ALLOWED_CONTENT_TYPES =
                Set.of(IrContentType.TEXT, IrContentType.IMAGE, IrContentType.FILE);

        public ToolResultBlock {
            if (toolCallId == null || toolCallId.isBlank()) {
                throw new IllegalArgumentException("toolCallId must not be blank");
            }
            if (content == null) {
                throw new IllegalArgumentException("content must not be null");
            }
            content = List.copyOf(content);
            for (IrContentBlock block : content) {
                if (!ALLOWED_CONTENT_TYPES.contains(block.type())) {
                    throw new IllegalArgumentException(
                            "tool_result content does not support " + block.type());
                }
            }
        }

        @Override
        public IrContentType type() {
            return IrContentType.TOOL_RESULT;
        }
    }

    record ThinkingBlock(String thinking, IrThinkingReplay replay) implements IrContentBlock {

        public ThinkingBlock {
            if (thinking == null) {
                throw new IllegalArgumentException("thinking must not be null");
            }
            if (replay instanceof IrThinkingReplay.OpenAiResponses responses
                    && !thinking.equals(responses.text())) {
                throw new IllegalArgumentException("thinking text must match reasoning replay data");
            }
        }

        public static ThinkingBlock responses(IrThinkingReplay.OpenAiResponses replay) {
            return new ThinkingBlock(replay.text(), replay);
        }

        @Override
        public IrContentType type() {
            return IrContentType.THINKING;
        }
    }

    record RefusalBlock(String refusal) implements IrContentBlock {

        public RefusalBlock {
            if (refusal == null) {
                throw new IllegalArgumentException("refusal must not be null");
            }
        }

        @Override
        public IrContentType type() {
            return IrContentType.REFUSAL;
        }
    }
}
