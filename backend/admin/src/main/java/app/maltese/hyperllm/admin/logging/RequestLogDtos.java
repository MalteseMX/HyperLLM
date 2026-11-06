package app.maltese.hyperllm.admin.logging;

import app.maltese.hyperllm.common.archive.RequestArchivePayload;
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
            UUID walletId,
            String inboundProtocol,
            String upstreamProtocol,
            String model,
            UUID providerId,
            String providerModel,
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
            boolean riskFlagged,
            String retentionTier,
            boolean hasArchive
    ) {
    }

    public record RequestLogPageResponse(
            List<RequestLogResponse> items,
            int limit,
            int offset,
            boolean hasMore
    ) {
    }

    public record ToolCallResponse(
            String id,
            String name,
            String arguments
    ) {
    }

    public record ArchivedResponseBody(
            String text,
            String thinking,
            List<ToolCallResponse> toolCalls,
            String finishReason,
            String error,
            String rawBody
    ) {
    }

    public record RequestPayloadResponse(
            UUID requestId,
            Instant occurredAt,
            UUID workspaceId,
            UUID projectId,
            UUID apiKeyId,
            String model,
            String inboundProtocol,
            String upstreamProtocol,
            boolean stream,
            boolean zdr,
            boolean riskFlagged,
            String retentionTier,
            int statusCode,
            String outcome,
            String errorType,
            String requestBody,
            ArchivedResponseBody response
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
                event.walletId(),
                event.inboundProtocol(),
                event.upstreamProtocol(),
                event.model(),
                event.providerId(),
                event.providerModel(),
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
                event.riskFlagged(),
                event.retentionTier(),
                event.archivePointer() != null);
    }

    static RequestPayloadResponse map(RequestArchivePayload payload) {
        ArchivedResponseBody response = null;
        if (payload.response() != null) {
            List<ToolCallResponse> calls = payload.response().toolCalls().stream()
                    .map(c -> new ToolCallResponse(c.id(), c.name(), c.arguments()))
                    .toList();
            response = new ArchivedResponseBody(
                    payload.response().text(),
                    payload.response().thinking(),
                    calls,
                    payload.response().finishReason(),
                    payload.response().error(),
                    payload.response().rawBody());
        }
        return new RequestPayloadResponse(
                payload.requestId(),
                payload.occurredAt(),
                payload.workspaceId(),
                payload.projectId(),
                payload.apiKeyId(),
                payload.model(),
                payload.inboundProtocol(),
                payload.upstreamProtocol(),
                payload.stream(),
                payload.zdr(),
                payload.riskFlagged(),
                payload.retentionTier(),
                payload.statusCode(),
                payload.outcome(),
                payload.errorType(),
                payload.requestBody(),
                response);
    }
}
