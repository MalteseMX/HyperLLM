package app.maltese.hyperllm.protocol.ir;

import java.util.ArrayList;
import java.util.List;

/** Operations on ordered conversation history shared by protocol adapters. */
public final class IrConversation {

    private IrConversation() {
    }

    /**
     * Groups assistant fragments, consecutive results and their following user content
     * into a tool reply turn. Existing mixed user message boundaries remain
     * intact. No blocks are sorted and no assistant boundary is crossed.
     */
    public static List<IrMessage> groupToolTurns(List<IrMessage> messages) {
        List<IrMessage> grouped = new ArrayList<>();
        for (int i = 0; i < messages.size(); i++) {
            IrMessage message = messages.get(i);
            if (message.role() == IrRole.ASSISTANT) {
                List<IrContentBlock> content = new ArrayList<>(message.content());
                while (i + 1 < messages.size()
                        && messages.get(i + 1).role() == IrRole.ASSISTANT) {
                    content.addAll(messages.get(++i).content());
                }
                grouped.add(new IrMessage(IrRole.ASSISTANT, content));
                continue;
            }
            if (message.role() != IrRole.TOOL) {
                grouped.add(message);
                continue;
            }
            List<IrContentBlock> content = new ArrayList<>(message.content());
            while (i + 1 < messages.size() && messages.get(i + 1).role() == IrRole.TOOL) {
                content.addAll(messages.get(++i).content());
            }
            IrRole role = IrRole.TOOL;
            if (i + 1 < messages.size()) {
                IrMessage next = messages.get(i + 1);
                if (next.role() == IrRole.USER && next.content().stream()
                        .noneMatch(IrContentBlock.ToolResultBlock.class::isInstance)) {
                    content.addAll(next.content());
                    role = IrRole.USER;
                    i++;
                }
            }
            grouped.add(new IrMessage(role, content));
        }
        return List.copyOf(grouped);
    }
}
