package app.maltese.hyperllm.admin.logging;

import app.maltese.hyperllm.admin.response.ApiResponse;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.web.AdminResponses;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.UUID;

@RestController
@RequestMapping("/v1/admin/workspaces/{workspaceId}/request-logs")
public class RequestLogController {

    private final RequestLogService service;

    public RequestLogController(RequestLogService service) {
        this.service = service;
    }

    @GetMapping
    public ResponseEntity<ApiResponse<RequestLogDtos.RequestLogPageResponse>> list(
            @PathVariable UUID workspaceId,
            @RequestParam(required = false) String from,
            @RequestParam(required = false) String to,
            @RequestParam(required = false) String model,
            @RequestParam(required = false) String outcome,
            @RequestParam(name = "project_id", required = false) UUID projectId,
            @RequestParam(required = false) Integer limit,
            @RequestParam(required = false) Integer offset
    ) {
        return AdminResponses.ok(service.list(
                workspaceId, from, to, model, outcome, projectId, limit, offset));
    }

    @GetMapping("/{requestId}/payload")
    public ResponseEntity<ApiResponse<RequestLogDtos.RequestPayloadResponse>> payload(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID workspaceId,
            @PathVariable UUID requestId
    ) {
        return AdminResponses.ok(service.getPayload(principal, workspaceId, requestId));
    }
}
