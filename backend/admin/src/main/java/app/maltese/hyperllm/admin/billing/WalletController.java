package app.maltese.hyperllm.admin.billing;

import app.maltese.hyperllm.admin.response.ApiResponse;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.web.AdminResponses;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.UUID;

@RestController
@RequestMapping("/v1/admin/workspaces/{workspaceId}")
public class WalletController {

    private final WalletService service;

    public WalletController(WalletService service) {
        this.service = service;
    }

    @GetMapping("/wallet")
    public ResponseEntity<ApiResponse<WalletDtos.WalletResponse>> get(
            @PathVariable UUID workspaceId
    ) {
        return AdminResponses.ok(service.get(workspaceId));
    }

    @PostMapping("/wallet")
    public ResponseEntity<ApiResponse<WalletDtos.WalletResponse>> create(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID workspaceId,
            @Valid @RequestBody WalletDtos.CreateWalletRequest request
    ) {
        WalletDtos.WalletResponse wallet = service.create(principal, workspaceId, request);
        return AdminResponses.created(wallet, "/v1/admin/workspaces/" + workspaceId + "/wallet");
    }

    @PostMapping("/wallet/adjustments")
    public ResponseEntity<ApiResponse<WalletDtos.WalletResponse>> adjust(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID workspaceId,
            @Valid @RequestBody WalletDtos.AdjustWalletRequest request
    ) {
        return AdminResponses.ok(service.adjust(principal, workspaceId, request));
    }
}
