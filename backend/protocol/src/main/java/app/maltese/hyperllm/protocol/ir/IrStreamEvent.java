package app.maltese.hyperllm.protocol.ir;

import java.util.Set;

/**
 * A canonical IR streaming event.
 *
 * <p>Block starts define content order and block indices retain their identity.
 * A thinking completion replaces provisional replay metadata for that block.</p>
 */
public sealed interface IrStreamEvent permits
        IrStreamEvent.ResponseStart,
        IrStreamEvent.MessageStart,
        IrStreamEvent.ContentBlockStart,
        IrStreamEvent.ContentBlockDelta,
        IrStreamEvent.ContentBlockStop,
        IrStreamEvent.ToolInputDelta,
        IrStreamEvent.ThinkingSignatureDelta,
        IrStreamEvent.ThinkingBlockCompleted,
        IrStreamEvent.UsageEvent,
        IrStreamEvent.ResponseCompleted,
        IrStreamEvent.ErrorEvent {

    record ResponseStart(String id, String model, long createdAt) implements IrStreamEvent {

        public ResponseStart {
            if (id == null || id.isBlank()) {
                throw new IllegalArgumentException("id must not be blank");
            }
            if (model == null || model.isBlank()) {
                throw new IllegalArgumentException("model must not be blank");
            }
            if (createdAt < 0) {
                throw new IllegalArgumentException("createdAt must not be negative");
            }
        }
    }

    record MessageStart(String messageId, IrRole role) implements IrStreamEvent {

        public MessageStart {
            if (messageId == null || messageId.isBlank()) {
                throw new IllegalArgumentException("messageId must not be blank");
            }
            if (role == null) {
                throw new IllegalArgumentException("role must not be null");
            }
        }
    }

    record ContentBlockStart(
            int index, IrContentType type, String id, String name, IrThinkingReplay thinkingReplay)
            implements IrStreamEvent {

        public ContentBlockStart {
            if (index < 0) {
                throw new IllegalArgumentException("index must not be negative");
            }
            if (type == null) {
                throw new IllegalArgumentException("type must not be null");
            }
            if (thinkingReplay != null && type != IrContentType.THINKING) {
                throw new IllegalArgumentException("thinking replay requires a thinking block");
            }
            if (type == IrContentType.TOOL_CALL) {
                if (id == null || id.isBlank() || name == null || name.isBlank()) {
                    throw new IllegalArgumentException(
                            "tool call block start requires id and name");
                }
            } else if (id != null || name != null) {
                throw new IllegalArgumentException(
                        "id and name are only valid for tool call block starts");
            }
        }

        public ContentBlockStart(int index, IrContentType type, String id, String name) {
            this(index, type, id, name, null);
        }

        public ContentBlockStart(int index, IrContentType type) {
            this(index, type, null, null, null);
        }
    }

    record ContentBlockDelta(int index, IrContentType type, String delta) implements IrStreamEvent {

        private static final Set<IrContentType> ALLOWED_TYPES =
                Set.of(IrContentType.TEXT, IrContentType.THINKING, IrContentType.REFUSAL);

        public ContentBlockDelta {
            if (index < 0) {
                throw new IllegalArgumentException("index must not be negative");
            }
            if (type == null || !ALLOWED_TYPES.contains(type)) {
                throw new IllegalArgumentException("unsupported delta content type: " + type);
            }
            if (delta == null) {
                throw new IllegalArgumentException("delta must not be null");
            }
        }
    }

    record ContentBlockStop(int index) implements IrStreamEvent {

        public ContentBlockStop {
            if (index < 0) {
                throw new IllegalArgumentException("index must not be negative");
            }
        }
    }

    record ToolInputDelta(int index, String partialJson) implements IrStreamEvent {

        public ToolInputDelta {
            if (index < 0) {
                throw new IllegalArgumentException("index must not be negative");
            }
            if (partialJson == null) {
                throw new IllegalArgumentException("partialJson must not be null");
            }
        }
    }

    record ThinkingSignatureDelta(int index, String signature) implements IrStreamEvent {

        public ThinkingSignatureDelta {
            if (index < 0) {
                throw new IllegalArgumentException("index must not be negative");
            }
            if (signature == null) {
                throw new IllegalArgumentException("signature must not be null");
            }
        }
    }

    /** Final replay data replaces the provisional data from ContentBlockStart. */
    record ThinkingBlockCompleted(int index, IrContentBlock.ThinkingBlock block)
            implements IrStreamEvent {

        public ThinkingBlockCompleted {
            if (index < 0 || block == null) {
                throw new IllegalArgumentException("thinking completion requires index and block");
            }
        }
    }

    record UsageEvent(IrUsage usage) implements IrStreamEvent {

        public UsageEvent {
            if (usage == null) {
                throw new IllegalArgumentException("usage must not be null");
            }
        }
    }

    record ResponseCompleted(IrFinishReason finishReason) implements IrStreamEvent {

        public ResponseCompleted {
            if (finishReason == null) {
                throw new IllegalArgumentException("finishReason must not be null");
            }
        }
    }

    record ErrorEvent(IrError error) implements IrStreamEvent {

        public ErrorEvent {
            if (error == null) {
                throw new IllegalArgumentException("error must not be null");
            }
        }
    }
}
