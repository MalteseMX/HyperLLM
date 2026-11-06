package app.maltese.hyperllm.gateway.archive;

import app.maltese.hyperllm.common.archive.RequestArchivePayload;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.json.JsonSupport;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/**
 * Reconstructs the full assistant response (text, thinking, tool calls, finish reason)
 * from streaming {@link IrStreamEvent}s or a non-streaming {@link IrResponse}.
 */
public final class StreamResponseAssembler {

    private static final int MAX_CAPTURED_CHARS = 4 * 1024 * 1024;

    private final StringBuilder text = new StringBuilder();
    private final StringBuilder thinking = new StringBuilder();
    private final Map<Integer, ToolCallAccumulator> toolCalls = new LinkedHashMap<>();
    private String finishReason;
    private String error;

    public synchronized void accept(IrStreamEvent event) {
        if (event instanceof IrStreamEvent.ContentBlockStart start) {
            if (start.type() == IrContentType.TOOL_CALL) {
                toolCalls.put(start.index(), new ToolCallAccumulator(start.id(), start.name()));
            }
        } else if (event instanceof IrStreamEvent.ContentBlockDelta delta) {
            if (delta.type() == IrContentType.TEXT || delta.type() == IrContentType.REFUSAL) {
                appendBounded(text, delta.delta());
            } else if (delta.type() == IrContentType.THINKING) {
                appendBounded(thinking, delta.delta());
            }
        } else if (event instanceof IrStreamEvent.ToolInputDelta toolDelta) {
            ToolCallAccumulator acc = toolCalls.get(toolDelta.index());
            if (acc != null) {
                appendBounded(acc.arguments, toolDelta.partialJson());
            }
        } else if (event instanceof IrStreamEvent.ThinkingBlockCompleted completed) {
            if (thinking.isEmpty() && !completed.block().thinking().isEmpty()) {
                appendBounded(thinking, completed.block().thinking());
            }
        } else if (event instanceof IrStreamEvent.ResponseCompleted completed) {
            this.finishReason = completed.finishReason().name().toLowerCase(Locale.ROOT);
        } else if (event instanceof IrStreamEvent.ErrorEvent err) {
            this.error = err.error().message();
        }
    }

    public synchronized RequestArchivePayload.ArchivedResponse build(String errorOverride) {
        List<RequestArchivePayload.ToolCall> calls = toolCalls.values().stream()
                .map(acc -> new RequestArchivePayload.ToolCall(
                        acc.id, acc.name, acc.arguments.toString()))
                .toList();
        return new RequestArchivePayload.ArchivedResponse(
                text.isEmpty() ? null : text.toString(),
                thinking.isEmpty() ? null : thinking.toString(),
                calls,
                finishReason,
                errorOverride != null ? errorOverride : error,
                null);
    }

    public static RequestArchivePayload.ArchivedResponse fromResponse(
            IrResponse response,
            String rawBody
    ) {
        StringBuilder text = new StringBuilder();
        StringBuilder thinking = new StringBuilder();
        List<RequestArchivePayload.ToolCall> calls = new ArrayList<>();
        for (IrContentBlock block : response.content()) {
            if (block instanceof IrContentBlock.TextBlock tb) {
                text.append(tb.text());
            } else if (block instanceof IrContentBlock.RefusalBlock rb) {
                text.append(rb.refusal());
            } else if (block instanceof IrContentBlock.ThinkingBlock th) {
                thinking.append(th.thinking());
            } else if (block instanceof IrContentBlock.ToolCallBlock tc) {
                calls.add(new RequestArchivePayload.ToolCall(
                        tc.id(), tc.name(), JsonSupport.write(tc.arguments())));
            }
        }
        return new RequestArchivePayload.ArchivedResponse(
                text.isEmpty() ? null : text.toString(),
                thinking.isEmpty() ? null : thinking.toString(),
                calls,
                response.finishReason().name().toLowerCase(Locale.ROOT),
                null,
                rawBody);
    }

    private static void appendBounded(StringBuilder sb, String chunk) {
        int remaining = MAX_CAPTURED_CHARS - sb.length();
        if (remaining <= 0 || chunk == null || chunk.isEmpty()) {
            return;
        }
        if (chunk.length() <= remaining) {
            sb.append(chunk);
        } else {
            sb.append(chunk, 0, remaining);
        }
    }

    private static final class ToolCallAccumulator {
        final String id;
        final String name;
        final StringBuilder arguments = new StringBuilder();

        ToolCallAccumulator(String id, String name) {
            this.id = id;
            this.name = name;
        }
    }
}
