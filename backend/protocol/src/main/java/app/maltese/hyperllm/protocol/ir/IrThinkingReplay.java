package app.maltese.hyperllm.protocol.ir;

import java.util.List;
import java.util.Set;

/** Protocol-specific replay data. Opaque data is only valid in its source protocol. */
public sealed interface IrThinkingReplay permits
        IrThinkingReplay.Anthropic, IrThinkingReplay.OpenAiResponses {

    record Anthropic(String signature) implements IrThinkingReplay {
    }

    record OpenAiResponses(
            String id,
            List<String> summary,
            List<String> content,
            String encryptedContent,
            String status
    ) implements IrThinkingReplay {

        public OpenAiResponses {
            if (id == null || id.isBlank()) {
                throw new IllegalArgumentException("reasoning id must not be blank");
            }
            if (summary == null) {
                throw new IllegalArgumentException("reasoning summary must not be null");
            }
            summary = List.copyOf(summary);
            content = content == null ? null : List.copyOf(content);
            if (status != null && !Set.of("in_progress", "completed", "incomplete").contains(status)) {
                throw new IllegalArgumentException("unsupported reasoning status");
            }
        }

        public String text() {
            return String.join("", summary) + (content == null ? "" : String.join("", content));
        }
    }
}
