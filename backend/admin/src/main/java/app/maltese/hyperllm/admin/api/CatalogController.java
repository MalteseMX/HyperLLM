package app.maltese.hyperllm.admin.api;

import app.maltese.hyperllm.admin.application.CatalogService;
import app.maltese.hyperllm.admin.dto.CatalogDtos;
import app.maltese.hyperllm.admin.security.AdminPrincipal;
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
import org.springframework.web.bind.annotation.RestController;

import java.util.List;
import java.util.UUID;

@RestController
@RequestMapping("/v1/admin")
public class CatalogController {

    private final CatalogService service;

    public CatalogController(CatalogService service) {
        this.service = service;
    }

    @GetMapping("/model-groups")
    public ResponseEntity<ApiResponse<List<CatalogDtos.ModelGroupResponse>>> groups() {
        return AdminResponses.ok(service.listGroups());
    }

    @PostMapping("/model-groups")
    public ResponseEntity<ApiResponse<CatalogDtos.ModelGroupResponse>> createGroup(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @Valid @RequestBody CatalogDtos.CreateModelGroupRequest request
    ) {
        CatalogDtos.ModelGroupResponse group = service.createGroup(principal, request);
        return AdminResponses.created(group, "/v1/admin/model-groups/" + group.id());
    }

    @GetMapping("/model-groups/{id}")
    public ResponseEntity<ApiResponse<CatalogDtos.ModelGroupResponse>> getGroup(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.getGroup(id));
    }

    @PatchMapping("/model-groups/{id}")
    public ResponseEntity<ApiResponse<CatalogDtos.ModelGroupResponse>> updateGroup(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody CatalogDtos.UpdateModelGroupRequest request
    ) {
        return AdminResponses.ok(service.updateGroup(principal, id, request));
    }

    @GetMapping("/model-groups/{id}/downstream-models")
    public ResponseEntity<ApiResponse<List<CatalogDtos.DownstreamModelResponse>>> downstream(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.listDownstream(id));
    }

    @PostMapping("/model-groups/{id}/downstream-models")
    public ResponseEntity<ApiResponse<CatalogDtos.DownstreamModelResponse>> createDownstream(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody CatalogDtos.CreateDownstreamModelRequest request
    ) {
        CatalogDtos.DownstreamModelResponse model =
                service.createDownstream(principal, id, request);
        return AdminResponses.created(model, "/v1/admin/downstream-models/" + model.id());
    }

    @GetMapping("/downstream-models/{id}")
    public ResponseEntity<ApiResponse<CatalogDtos.DownstreamModelResponse>> getDownstream(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.getDownstream(id));
    }

    @PatchMapping("/downstream-models/{id}")
    public ResponseEntity<ApiResponse<CatalogDtos.DownstreamModelResponse>> updateDownstream(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody CatalogDtos.UpdateDownstreamModelRequest request
    ) {
        return AdminResponses.ok(service.updateDownstream(principal, id, request));
    }

    @GetMapping("/downstream-models/{id}/routes")
    public ResponseEntity<ApiResponse<List<CatalogDtos.RouteResponse>>> routes(
            @PathVariable UUID id
    ) {
        return AdminResponses.ok(service.listRoutes(id));
    }

    @PostMapping("/downstream-models/{id}/routes")
    public ResponseEntity<ApiResponse<CatalogDtos.RouteResponse>> createRoute(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody CatalogDtos.CreateRouteRequest request
    ) {
        CatalogDtos.RouteResponse route = service.createRoute(principal, id, request);
        return AdminResponses.created(route, "/v1/admin/routes/" + route.id());
    }

    @GetMapping("/routes/{id}")
    public ResponseEntity<ApiResponse<CatalogDtos.RouteResponse>> getRoute(@PathVariable UUID id) {
        return AdminResponses.ok(service.getRoute(id));
    }

    @PatchMapping("/routes/{id}")
    public ResponseEntity<ApiResponse<CatalogDtos.RouteResponse>> updateRoute(
            @RequestAttribute(AdminPrincipal.ATTRIBUTE) AdminPrincipal principal,
            @PathVariable UUID id,
            @Valid @RequestBody CatalogDtos.UpdateRouteRequest request
    ) {
        return AdminResponses.ok(service.updateRoute(principal, id, request));
    }
}
