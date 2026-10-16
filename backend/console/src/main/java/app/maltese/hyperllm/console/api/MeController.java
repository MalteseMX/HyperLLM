package app.maltese.hyperllm.console.api;

import app.maltese.hyperllm.common.response.ApiResponse;
import app.maltese.hyperllm.console.application.MeService;
import app.maltese.hyperllm.console.dto.MeDtos;
import app.maltese.hyperllm.console.security.UserPrincipal;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/v1/console/me")
public class MeController {

    private final MeService service;

    public MeController(MeService service) {
        this.service = service;
    }

    @GetMapping
    public ResponseEntity<ApiResponse<MeDtos.UserResponse>> get(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal
    ) {
        return ConsoleResponses.ok(service.get(principal));
    }

    @PatchMapping
    public ResponseEntity<ApiResponse<MeDtos.UserResponse>> update(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @Valid @RequestBody MeDtos.UpdateMeRequest request
    ) {
        return ConsoleResponses.ok(service.update(principal, request));
    }
}
