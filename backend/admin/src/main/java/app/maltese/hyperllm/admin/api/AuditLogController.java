package app.maltese.hyperllm.admin.api;

import app.maltese.hyperllm.admin.application.AuditLogService;
import app.maltese.hyperllm.admin.dto.AuditDtos;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.common.response.ApiResponse;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.UUID;

@RestController
@RequestMapping("/v1/admin/audit-logs")
public class AuditLogController {

    private final AuditLogService service;

    public AuditLogController(AuditLogService service) {
        this.service = service;
    }

    @GetMapping
    public ResponseEntity<ApiResponse<PageResult<AuditDtos.AuditLogResponse>>> list(
            @RequestParam(required = false) UUID workspace_id,
            @RequestParam(required = false) String actor_type,
            @RequestParam(required = false) UUID actor_id,
            @RequestParam(required = false) Integer limit,
            @RequestParam(required = false) Integer offset
    ) {
        return AdminResponses.ok(service.list(
                workspace_id, actor_type, actor_id, PageRequest.of(limit, offset)));
    }
}
