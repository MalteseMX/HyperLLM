package app.maltese.hyperllm.console.logging;

import app.maltese.hyperllm.console.response.ApiResponse;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.console.web.ConsoleResponses;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.UUID;

@RestController
@RequestMapping("/v1/console/workspaces/{workspaceId}/request-logs")
public class RequestLogController {

    private final RequestLogService service;

    public RequestLogController(RequestLogService service) {
        this.service = service;
    }

    @GetMapping
    public ResponseEntity<ApiResponse<RequestLogDtos.RequestLogPageResponse>> list(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID workspaceId,
            @RequestParam(required = false) String from,
            @RequestParam(required = false) String to,
            @RequestParam(required = false) String model,
            @RequestParam(required = false) String outcome,
            @RequestParam(name = "project_id", required = false) UUID projectId,
            @RequestParam(required = false) Integer limit,
            @RequestParam(required = false) Integer offset
    ) {
        return ConsoleResponses.ok(service.list(
                principal, workspaceId, from, to, model, outcome, projectId, limit, offset));
    }
}
