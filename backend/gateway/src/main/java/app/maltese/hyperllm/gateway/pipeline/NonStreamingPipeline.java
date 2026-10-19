package app.maltese.hyperllm.gateway.pipeline;

import app.maltese.hyperllm.gateway.auth.ApiKeyAuthenticator;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.routing.RouteSelector;
import app.maltese.hyperllm.gateway.routing.SelectedRoute;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshotStore;
import app.maltese.hyperllm.gateway.upstream.UpstreamClient;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import app.maltese.hyperllm.protocol.mapping.ResponseNormalizer;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;
import tools.jackson.databind.JsonNode;

@Service
public class NonStreamingPipeline {

    private final ApiKeyAuthenticator authenticator;
    private final GatewaySnapshotStore snapshots;
    private final RouteSelector routes;
    private final ProtocolAdapterRegistry adapters;
    private final UpstreamClient upstream;

    public NonStreamingPipeline(
            ApiKeyAuthenticator authenticator,
            GatewaySnapshotStore snapshots,
            RouteSelector routes,
            ProtocolAdapterRegistry adapters,
            UpstreamClient upstream
    ) {
        this.authenticator = authenticator;
        this.snapshots = snapshots;
        this.routes = routes;
        this.adapters = adapters;
        this.upstream = upstream;
    }

    public Mono<ResponseEntity<JsonNode>> handle(
            Protocol inboundProtocol,
            String body,
            ServerWebExchange exchange
    ) {
        ProtocolAdapter inbound = adapters.get(inboundProtocol);
        return authenticator.authenticate(exchange)
                .flatMap(principal -> parse(body, inbound))
                .flatMap(request -> {
                    if (request.stream()) {
                        return Mono.error(GatewayException.invalidRequest(
                                "streaming is not enabled yet"));
                    }
                    SelectedRoute selected = routes.select(
                            snapshots.current(), request.model());
                    ProtocolAdapter upstreamAdapter = adapters.get(
                            app.maltese.hyperllm.gateway.error.Protocols.fromUpstream(
                                    selected.providerModel().protocol()));
                    return upstream.request(selected, request, upstreamAdapter)
                            .map(wire -> {
                                IrResponse response = upstreamAdapter.readResponse(wire);
                                IrResponse normalized = ResponseNormalizer.normalize(
                                        response, request, request.model());
                                return ResponseEntity.ok()
                                        .contentType(MediaType.APPLICATION_JSON)
                                        .body(inbound.writeResponse(normalized));
                            });
                });
    }

    private Mono<IrRequest> parse(String body, ProtocolAdapter inbound) {
        return Mono.fromCallable(() -> inbound.readRequest(JsonSupport.parse(body)))
                .subscribeOn(Schedulers.boundedElastic());
    }
}
