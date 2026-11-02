package app.maltese.hyperllm.console.logging;

import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import app.maltese.hyperllm.common.clickhouse.RequestLogQuery;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import org.springframework.stereotype.Service;

import java.time.Instant;
import java.time.format.DateTimeParseException;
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

    public RequestLogService(
            WorkspaceRepository workspaces,
            ClickHouseRequestLogStore clickHouse
    ) {
        this.workspaces = workspaces;
        this.clickHouse = clickHouse;
    }

    public RequestLogDtos.RequestLogPageResponse list(
            UserPrincipal principal,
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
        workspaces.findMember(workspaceId, principal.id())
                .orElseThrow(() -> new ApiException(
                        ErrorCode.FORBIDDEN, "workspace membership required"));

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
