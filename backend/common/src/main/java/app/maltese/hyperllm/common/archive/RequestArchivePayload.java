package app.maltese.hyperllm.common.archive;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

public record RequestArchivePayload(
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
        ArchivedResponse response
) {

    public RequestArchivePayload withRequestBody(String updatedRequestBody) {
        return new RequestArchivePayload(
                requestId,
                occurredAt,
                workspaceId,
                projectId,
                apiKeyId,
                model,
                inboundProtocol,
                upstreamProtocol,
                stream,
                zdr,
                riskFlagged,
                retentionTier,
                statusCode,
                outcome,
                errorType,
                updatedRequestBody,
                response);
    }

    public record ArchivedResponse(
            String text,
            String thinking,
            List<ToolCall> toolCalls,
            String finishReason,
            String error,
            String rawBody
    ) {
        public ArchivedResponse {
            toolCalls = toolCalls == null ? List.of() : List.copyOf(toolCalls);
        }
    }

    public record ToolCall(
            String id,
            String name,
            String arguments
    ) {
    }
}
