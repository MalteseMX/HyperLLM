package app.maltese.hyperllm.console.logging;

import app.maltese.hyperllm.common.clickhouse.RequestLogPage;
import app.maltese.hyperllm.common.event.RequestLogEvent;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

public final class RequestLogDtos {

    private RequestLogDtos() {
    }

    public record UsageResponse(
            long inputTokens,
            long outputTokens,
            long cacheReadTokens,
            long cacheWriteTokens
    ) {
    }

    public record RequestLogResponse(
            UUID requestId,
            Instant occurredAt,
            UUID workspaceId,
            UUID projectId,
            UUID apiKeyId,
            String inboundProtocol,
            String model,
            boolean stream,
            int statusCode,
            String outcome,
            String errorType,
            long ttftMs,
            long durationMs,
            UsageResponse usage,
            String usageSource,
            String amount,
            String currency,
            boolean zdr,
            String retentionTier
    ) {
    }

    public record RequestLogPageResponse(
            List<RequestLogResponse> items,
            int limit,
            int offset,
            boolean hasMore
    ) {
    }

    static RequestLogPageResponse map(RequestLogPage page) {
        List<RequestLogResponse> items = page.items().stream()
                .map(RequestLogDtos::map)
                .toList();
        return new RequestLogPageResponse(items, page.limit(), page.offset(), page.hasMore());
    }

    static RequestLogResponse map(RequestLogEvent event) {
        return new RequestLogResponse(
                event.requestId(),
                event.occurredAt(),
                event.workspaceId(),
                event.projectId(),
                event.apiKeyId(),
                event.inboundProtocol(),
                event.model(),
                event.stream(),
                event.statusCode(),
                event.outcome(),
                event.errorType(),
                event.ttftMs(),
                event.durationMs(),
                new UsageResponse(
                        event.inputTokens(),
                        event.outputTokens(),
                        event.cacheReadTokens(),
                        event.cacheWriteTokens()),
                event.usageSource(),
                event.amount().toPlainString(),
                event.currency(),
                event.zdr(),
                event.retentionTier());
    }
}
