package app.maltese.hyperllm.admin.logging;

import app.maltese.hyperllm.admin.audit.AuditService;
import app.maltese.hyperllm.admin.error.ApiException;
import app.maltese.hyperllm.admin.error.ErrorCode;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.ArchiveStore;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;
import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import app.maltese.hyperllm.common.clickhouse.RequestLogQuery;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import org.springframework.stereotype.Service;
import tools.jackson.databind.ObjectMapper;

import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.Set;
import java.util.UUID;

@Service
public class RequestLogService {

    private static final Set<String> VALID_OUTCOMES = Set.of(
            RequestLogEvent.OUTCOME_SUCCESS,
            RequestLogEvent.OUTCOME_ERROR,
            RequestLogEvent.OUTCOME_CANCELED);

    private final WorkspaceRepository workspaces;
    private final ClickHouseRequestLogStore clickHouse;
    private final ArchiveStore archiveStore;
    private final ObjectMapper objectMapper;
    private final AuditService audit;

    public RequestLogService(
            WorkspaceRepository workspaces,
            ClickHouseRequestLogStore clickHouse,
            ArchiveStore archiveStore,
            ObjectMapper objectMapper,
            AuditService audit
    ) {
        this.workspaces = workspaces;
        this.clickHouse = clickHouse;
        this.archiveStore = archiveStore;
        this.objectMapper = objectMapper;
        this.audit = audit;
    }

    public RequestLogDtos.RequestLogPageResponse list(
            UUID workspaceId,
            String fromRaw,
            String toRaw,
            String model,
            String outcome,
            UUID projectId,
            Integer limit,
            Integer offset
    ) {
        workspaces.findById(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));

        Instant from = parseInstant(fromRaw, "from");
        Instant to = parseInstant(toRaw, "to");
        if (from != null && to != null && from.isAfter(to)) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "from must not be after to");
        }
        String normalizedOutcome = normalizeOutcome(outcome);
        int pageSize = limit == null ? RequestLogQuery.DEFAULT_LIMIT : limit;
        int pageOffset = offset == null ? 0 : offset;

        RequestLogQuery query;
        try {
            query = new RequestLogQuery(
                    workspaceId,
                    from,
                    to,
                    model,
                    normalizedOutcome,
                    projectId,
                    pageSize,
                    pageOffset);
        } catch (IllegalArgumentException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, e.getMessage());
        }

        try {
            return RequestLogDtos.map(clickHouse.query(query));
        } catch (RuntimeException e) {
            throw new ApiException(ErrorCode.SERVICE_UNAVAILABLE, "request log store unavailable", e);
        }
    }

    public RequestLogDtos.RequestPayloadResponse getPayload(
            AdminPrincipal actor,
            UUID workspaceId,
            UUID requestId
    ) {
        workspaces.findById(workspaceId)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "workspace not found"));

        RequestLogEvent event;
        try {
            event = clickHouse.findByRequestId(workspaceId, requestId)
                    .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "request log not found"));
        } catch (ApiException e) {
            throw e;
        } catch (RuntimeException e) {
            throw new ApiException(ErrorCode.SERVICE_UNAVAILABLE, "request log store unavailable", e);
        }

        ArchivePointer pointer = event.archivePointer();
        ArchivePointer requestPointer = event.requestArchivePointer();
        if (pointer == null) {
            throw new ApiException(ErrorCode.NOT_FOUND, "archived payload not available for this request");
        }

        RequestArchivePayload payload;
        try {
            payload = archiveStore.readPayload(requestPointer, pointer, objectMapper);
        } catch (NoSuchElementException e) {
            throw new ApiException(
                    ErrorCode.NOT_FOUND,
                    "archived payload not found (expired or segment still flushing)",
                    e);
        } catch (RuntimeException e) {
            throw new ApiException(ErrorCode.SERVICE_UNAVAILABLE, "archive store unavailable", e);
        }

        audit.record(
                actor,
                workspaceId,
                "view_payload",
                "request_log",
                requestId.toString(),
                null,
                JsonObject.of(Map.of(
                        "requestId", requestId.toString(),
                        "zdr", event.zdr(),
                        "retentionTier", event.retentionTier(),
                        "archiveKey", pointer.key())));

        return RequestLogDtos.map(payload);
    }

    private static Instant parseInstant(String value, String field) {
        if (value == null || value.isBlank()) {
            return null;
        }
        try {
            return Instant.parse(value.trim());
        } catch (DateTimeParseException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "invalid " + field + " timestamp");
        }
    }

    private static String normalizeOutcome(String outcome) {
        if (outcome == null || outcome.isBlank()) {
            return null;
        }
        String trimmed = outcome.trim();
        if (!VALID_OUTCOMES.contains(trimmed)) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "invalid outcome");
        }
        return trimmed;
    }
}
