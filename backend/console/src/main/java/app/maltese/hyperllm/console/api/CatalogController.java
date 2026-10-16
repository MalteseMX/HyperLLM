package app.maltese.hyperllm.console.api;

import app.maltese.hyperllm.common.response.ApiResponse;
import app.maltese.hyperllm.console.application.CatalogService;
import app.maltese.hyperllm.console.dto.CatalogDtos;
import app.maltese.hyperllm.console.security.UserPrincipal;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/v1/console/models")
public class CatalogController {

    private final CatalogService service;

    public CatalogController(CatalogService service) {
        this.service = service;
    }

    @GetMapping
    public ResponseEntity<ApiResponse<List<CatalogDtos.ModelResponse>>> list(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal
    ) {
        return ConsoleResponses.ok(service.listModels());
    }

    @GetMapping("/{name}")
    public ResponseEntity<ApiResponse<CatalogDtos.ModelResponse>> get(
            @RequestAttribute(UserPrincipal.ATTRIBUTE) UserPrincipal principal,
            @PathVariable String name
    ) {
        return ConsoleResponses.ok(service.getModel(name));
    }
}
