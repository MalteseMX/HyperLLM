package app.maltese.hyperllm.common.event;

import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.RetentionTier;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.Objects;
import java.util.UUID;

/**
 * Per-request metadata, latency, token usage, cost, and RustFS archive pointers.
 * Never carries prompt or response body payloads.
 */
public record RequestLogEvent(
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
        long inputTokens,
        long outputTokens,
        long cacheReadTokens,
        long cacheWriteTokens,
        String usageSource,
        BigDecimal amount,
        String currency,
        boolean zdr,
        boolean riskFlagged,
        String retentionTier,
        String archiveBucket,
        String archiveKey,
        long archiveOffset,
        int archiveLength,
        int archiveRecordOffset,
        int archiveRecordLength,
        String requestArchiveKey,
        long requestArchiveOffset,
        int requestArchiveLength,
        int requestArchiveRecordOffset,
        int requestArchiveRecordLength
) {

    public static final String OUTCOME_SUCCESS = "success";
    public static final String OUTCOME_ERROR = "error";
    public static final String OUTCOME_CANCELED = "canceled";

    public RequestLogEvent {
        Objects.requireNonNull(requestId, "requestId must not be null");
        Objects.requireNonNull(occurredAt, "occurredAt must not be null");
        Objects.requireNonNull(workspaceId, "workspaceId must not be null");
        Objects.requireNonNull(inboundProtocol, "inboundProtocol must not be null");
        Objects.requireNonNull(model, "model must not be null");
        Objects.requireNonNull(outcome, "outcome must not be null");
        Objects.requireNonNull(amount, "amount must not be null");
        if (ttftMs < 0) {
            ttftMs = 0;
        }
        if (durationMs < 0) {
            durationMs = 0;
        }
        if (inputTokens < 0 || outputTokens < 0 || cacheReadTokens < 0 || cacheWriteTokens < 0) {
            throw new IllegalArgumentException("token counts must not be negative");
        }
        if (retentionTier == null || retentionTier.isBlank()) {
            retentionTier = RetentionTier.resolve(zdr, riskFlagged).wireValue();
        }
        if (archiveOffset < 0) {
            archiveOffset = 0;
        }
        if (archiveLength < 0) {
            archiveLength = 0;
        }
        if (archiveRecordOffset < 0) {
            archiveRecordOffset = 0;
        }
        if (archiveRecordLength < 0) {
            archiveRecordLength = 0;
        }
        if (requestArchiveOffset < 0) {
            requestArchiveOffset = 0;
        }
        if (requestArchiveLength < 0) {
            requestArchiveLength = 0;
        }
        if (requestArchiveRecordOffset < 0) {
            requestArchiveRecordOffset = 0;
        }
        if (requestArchiveRecordLength < 0) {
            requestArchiveRecordLength = 0;
        }
    }

    public RequestLogEvent(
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
            long inputTokens,
            long outputTokens,
            long cacheReadTokens,
            long cacheWriteTokens,
            String usageSource,
            BigDecimal amount,
            String currency,
            boolean zdr,
            boolean riskFlagged,
            String retentionTier,
            String archiveBucket,
            String archiveKey,
            long archiveOffset,
            int archiveLength
    ) {
        this(
                requestId,
                occurredAt,
                workspaceId,
                projectId,
                apiKeyId,
                walletId,
                inboundProtocol,
                upstreamProtocol,
                model,
                providerId,
                providerModel,
                stream,
                statusCode,
                outcome,
                errorType,
                ttftMs,
                durationMs,
                inputTokens,
                outputTokens,
                cacheReadTokens,
                cacheWriteTokens,
                usageSource,
                amount,
                currency,
                zdr,
                riskFlagged,
                retentionTier,
                archiveBucket,
                archiveKey,
                archiveOffset,
                archiveLength,
                0,
                0,
                null,
                0L,
                0,
                0,
                0);
    }

    public RequestLogEvent(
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
            long inputTokens,
            long outputTokens,
            long cacheReadTokens,
            long cacheWriteTokens,
            String usageSource,
            BigDecimal amount,
            String currency
    ) {
        this(
                requestId,
                occurredAt,
                workspaceId,
                projectId,
                apiKeyId,
                walletId,
                inboundProtocol,
                upstreamProtocol,
                model,
                providerId,
                providerModel,
                stream,
                statusCode,
                outcome,
                errorType,
                ttftMs,
                durationMs,
                inputTokens,
                outputTokens,
                cacheReadTokens,
                cacheWriteTokens,
                usageSource,
                amount,
                currency,
                false,
                false,
                RetentionTier.STANDARD.wireValue(),
                null,
                null,
                0L,
                0);
    }

    public ArchivePointer archivePointer() {
        if (archiveBucket == null || archiveKey == null || archiveLength <= 0) {
            return null;
        }
        return new ArchivePointer(
                archiveBucket,
                archiveKey,
                archiveOffset,
                archiveLength,
                archiveRecordOffset,
                archiveRecordLength);
    }

    public ArchivePointer requestArchivePointer() {
        if (archiveBucket == null || requestArchiveKey == null || requestArchiveLength <= 0) {
            return null;
        }
        return new ArchivePointer(
                archiveBucket,
                requestArchiveKey,
                requestArchiveOffset,
                requestArchiveLength,
                requestArchiveRecordOffset,
                requestArchiveRecordLength);
    }
}
