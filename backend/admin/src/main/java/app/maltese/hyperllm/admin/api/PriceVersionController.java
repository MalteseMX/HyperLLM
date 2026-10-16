package app.maltese.hyperllm.admin.api;

import app.maltese.hyperllm.admin.application.PriceVersionService;
import app.maltese.hyperllm.admin.dto.PriceDtos;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.common.response.ApiResponse;
import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;
import java.util.UUID;

@RestController
@RequestMapping("/v1/admin/price-versions")
public class PriceVersionController {

    private final PriceVersionService service;

    public PriceVersionController(PriceVersionService service) {
        this.service = service;
    }

    @GetMapping
    public ResponseEntity<ApiResponse<List<PriceDtos.PriceVersionResponse>>> list(
            @RequestParam String scope,
            @RequestParam("target_id") UUID targetId
    ) {
        return AdminResponses.ok(service.list(scope, targetId));
    }

    @PostMapping
    public ResponseEntity<ApiResponse<PriceDtos.PriceVersionResponse>> create(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @Valid @RequestBody PriceDtos.CreatePriceVersionRequest request
    ) {
        PriceDtos.PriceVersionResponse price = service.create(principal, request);
        return AdminResponses.created(price, "/v1/admin/price-versions/" + price.id());
    }

    @GetMapping("/{id}")
    public ResponseEntity<ApiResponse<PriceDtos.PriceVersionResponse>> get(@PathVariable UUID id) {
        return AdminResponses.ok(service.get(id));
    }
}
