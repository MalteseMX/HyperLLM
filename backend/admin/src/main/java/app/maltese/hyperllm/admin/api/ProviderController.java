package app.maltese.hyperllm.admin.api;

import app.maltese.hyperllm.admin.application.ProviderService;
import app.maltese.hyperllm.admin.dto.ProviderDtos;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.pagination.PageRequest;
import app.maltese.hyperllm.common.pagination.PageResult;
import app.maltese.hyperllm.common.response.ApiResponse;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;
import java.util.UUID;

@RestController
@RequestMapping("/v1/admin")
public class ProviderController {

    private final ProviderService service;

    public ProviderController(ProviderService service) {
        this.service = service;
    }

    @GetMapping("/providers")
    public ResponseEntity<ApiResponse<PageResult<ProviderDtos.ProviderResponse>>> list(
            @RequestParam(required = false) Integer limit,
            @RequestParam(required = false) Integer offset
    ) {
        return AdminResponses.ok(service.list(PageRequest.of(limit, offset)));
    }

    @PostMapping("/providers")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderResponse>> create(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @Valid @RequestBody ProviderDtos.CreateProviderRequest request
    ) {
        ProviderDtos.ProviderResponse provider = service.create(principal, request);
        return AdminResponses.created(provider, "/v1/admin/providers/" + provider.id());
    }

    @GetMapping("/providers/{id}")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderResponse>> get(@PathVariable UUID id) {
        return AdminResponses.ok(service.get(id));
    }

    @PatchMapping("/providers/{id}")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderResponse>> update(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProviderDtos.UpdateProviderRequest request
    ) {
        return AdminResponses.ok(service.update(principal, id, request));
    }

    @PutMapping("/providers/{id}/credential")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderResponse>> setCredential(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProviderDtos.SetCredentialRequest request
    ) {
        return AdminResponses.ok(service.setCredential(principal, id, request));
    }

    @DeleteMapping("/providers/{id}/credential")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderResponse>> deleteCredential(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.deleteCredential(principal, id));
    }

    @GetMapping("/providers/{id}/models")
    public ResponseEntity<ApiResponse<List<ProviderDtos.ProviderModelResponse>>> models(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.listModels(id));
    }

    @PostMapping("/providers/{id}/models")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderModelResponse>> createModel(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProviderDtos.CreateProviderModelRequest request
    ) {
        ProviderDtos.ProviderModelResponse model = service.createModel(principal, id, request);
        return AdminResponses.created(model, "/v1/admin/provider-models/" + model.id());
    }

    @GetMapping("/provider-models/{id}")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderModelResponse>> getModel(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.getModel(id));
    }

    @PatchMapping("/provider-models/{id}")
    public ResponseEntity<ApiResponse<ProviderDtos.ProviderModelResponse>> updateModel(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody ProviderDtos.UpdateProviderModelRequest request
    ) {
        return AdminResponses.ok(service.updateModel(principal, id, request));
    }
}
