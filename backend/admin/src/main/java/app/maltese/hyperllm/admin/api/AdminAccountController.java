package app.maltese.hyperllm.admin.api;

import app.maltese.hyperllm.admin.application.AdminAccountService;
import app.maltese.hyperllm.admin.dto.AccountDtos;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.common.response.ApiResponse;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.UUID;

@RestController
@RequestMapping("/v1/admin/admins")
public class AdminAccountController {

    private final AdminAccountService service;

    public AdminAccountController(AdminAccountService service) {
        this.service = service;
    }

    @GetMapping("/me")
    public ResponseEntity<ApiResponse<AccountDtos.AdminAccountResponse>> me(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal
    ) {
        return AdminResponses.ok(service.get(principal.id()));
    }

    @GetMapping
    public ResponseEntity<ApiResponse<PageResult<AccountDtos.AdminAccountResponse>>> list(
            @RequestParam(required = false) Integer limit,
            @RequestParam(required = false) Integer offset
    ) {
        return AdminResponses.ok(service.list(PageRequest.of(limit, offset)));
    }

    @PostMapping
    public ResponseEntity<ApiResponse<AccountDtos.AdminAccountResponse>> create(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @Valid @RequestBody AccountDtos.CreateAdminAccountRequest request
    ) {
        AccountDtos.AdminAccountResponse account = service.create(principal, request);
        return AdminResponses.created(account, "/v1/admin/admins/" + account.id());
    }

    @GetMapping("/{id}")
    public ResponseEntity<ApiResponse<AccountDtos.AdminAccountResponse>> get(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.get(id));
    }

    @PatchMapping("/{id}")
    public ResponseEntity<ApiResponse<AccountDtos.AdminAccountResponse>> update(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody AccountDtos.UpdateAdminAccountRequest request
    ) {
        return AdminResponses.ok(service.update(principal, id, request));
    }
}
