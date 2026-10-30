package app.maltese.hyperllm.console.billing;

import app.maltese.hyperllm.console.response.ApiResponse;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.console.web.ConsoleResponses;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.UUID;

@RestController
@RequestMapping("/v1/console/workspaces/{workspaceId}")
public class WalletController {

    private final WalletService service;

    public WalletController(WalletService service) {
        this.service = service;
    }

    @GetMapping("/wallet")
    public ResponseEntity<ApiResponse<WalletDtos.WalletResponse>> wallet(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable UUID workspaceId
    ) {
        return ConsoleResponses.ok(service.get(principal, workspaceId));
    }
}
