package app.maltese.hyperllm.gateway.pipeline;

import app.maltese.hyperllm.gateway.auth.ApiKeyAuthenticator;
import app.maltese.hyperllm.gateway.auth.ApiKeyPrincipal;
import app.maltese.hyperllm.gateway.billing.BillingService;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.routing.RouteSelector;
import app.maltese.hyperllm.gateway.routing.SelectedRoute;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshotStore;
import app.maltese.hyperllm.gateway.upstream.UpstreamClient;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamReader;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamWriter;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import app.maltese.hyperllm.protocol.mapping.ResponseNormalizer;
import app.maltese.hyperllm.protocol.sse.SseDecoder;
import app.maltese.hyperllm.protocol.sse.SseEncoder;
import app.maltese.hyperllm.protocol.sse.SseEvent;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.core.io.buffer.DataBufferFactory;
import org.springframework.core.io.buffer.DataBufferUtils;
import org.springframework.core.io.buffer.DefaultDataBufferFactory;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;
import tools.jackson.databind.JsonNode;

import java.nio.charset.StandardCharsets;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicReference;

@Service
public class GatewayPipeline {

    private final ApiKeyAuthenticator authenticator;
    private final GatewaySnapshotStore snapshots;
    private final RouteSelector routes;
    private final ProtocolAdapterRegistry adapters;
    private final UpstreamClient upstream;
    private final BillingService billing;

    public GatewayPipeline(
            ApiKeyAuthenticator authenticator,
            GatewaySnapshotStore snapshots,
            RouteSelector routes,
            ProtocolAdapterRegistry adapters,
            UpstreamClient upstream,
            BillingService billing
    ) {
        this.authenticator = authenticator;
        this.snapshots = snapshots;
        this.routes = routes;
        this.adapters = adapters;
        this.upstream = upstream;
        this.billing = billing;
    }

    public Mono<ResponseEntity<Flux<DataBuffer>>> handle(
            Protocol inboundProtocol,
            String body,
            ServerWebExchange exchange
    ) {
        ProtocolAdapter inbound = adapters.get(inboundProtocol);
        return authenticator.authenticate(exchange)
                .flatMap(principal -> parse(body, inbound)
                        .flatMap(request -> {
                            SelectedRoute selected = routes.select(
                                    snapshots.current(), request.model());
                            UUID requestId = UUID.randomUUID();
                            return billing.reserve(
                                            principal, requestId, body, selected.price())
                                    .flatMap(hold -> request.stream()
                                            ? stream(inbound, request, principal,
                                                    selected, requestId, hold, body)
                                            : nonStreaming(inbound, request, principal,
                                                    selected, requestId, hold, body));
                        }));
    }

    private Mono<ResponseEntity<Flux<DataBuffer>>> nonStreaming(
            ProtocolAdapter inbound,
            IrRequest request,
            ApiKeyPrincipal principal,
            SelectedRoute selected,
            UUID requestId,
            BillingService.Hold hold,
            String body
    ) {
        ProtocolAdapter upstreamAdapter = adapters.get(
                app.maltese.hyperllm.gateway.error.Protocols.fromUpstream(
                        selected.providerModel().protocol()));
        return upstream.request(selected, request, upstreamAdapter)
                .onErrorResume(error -> billing.release(principal, requestId)
                        .then(Mono.error(error)))
                .flatMap(wire -> {
                    IrResponse response = upstreamAdapter.readResponse(wire);
                    IrResponse normalized = ResponseNormalizer.normalize(
                            response, request, request.model());
                    byte[] bytes = JsonSupport.write(inbound.writeResponse(normalized))
                            .getBytes(StandardCharsets.UTF_8);
                    return billing.settle(
                                    principal,
                                    requestId,
                                    selected.price(),
                                    response.usage(),
                                    body,
                                    hold.amount())
                            .thenReturn(ResponseEntity.ok()
                                    .contentType(MediaType.APPLICATION_JSON)
                                    .body(Flux.just(DefaultDataBufferFactory.sharedInstance
                                            .wrap(bytes))));
                });
    }

    private Mono<ResponseEntity<Flux<DataBuffer>>> stream(
            ProtocolAdapter inbound,
            IrRequest request,
            ApiKeyPrincipal principal,
            SelectedRoute selected,
            UUID requestId,
            BillingService.Hold hold,
            String body
    ) {
        ProtocolAdapter upstreamAdapter = adapters.get(
                app.maltese.hyperllm.gateway.error.Protocols.fromUpstream(
                        selected.providerModel().protocol()));
        AtomicReference<IrUsage> usage = new AtomicReference<>();
        Flux<DataBuffer> bodyStream = upstream.stream(selected, request, upstreamAdapter);

        Flux<DataBuffer> encoded = encodeStream(
                bodyStream, upstreamAdapter, inbound, request, usage)
                .concatWith(Flux.defer(() -> billing.settle(
                                principal,
                                requestId,
                                selected.price(),
                                usage.get(),
                                body,
                                hold.amount())
                        .thenMany(Flux.empty())))
                .doOnCancel(() -> billing.release(principal, requestId).subscribe());

        return Mono.just(ResponseEntity.ok()
                .contentType(MediaType.TEXT_EVENT_STREAM)
                .header(HttpHeaders.CACHE_CONTROL, "no-cache")
                .header("X-Accel-Buffering", "no")
                .body(encoded));
    }

    private Flux<DataBuffer> encodeStream(
            Flux<DataBuffer> upstreamBody,
            ProtocolAdapter upstreamAdapter,
            ProtocolAdapter inbound,
            IrRequest request,
            AtomicReference<IrUsage> usage
    ) {
        return Flux.defer(() -> {
            SseDecoder decoder = new SseDecoder();
            ProtocolStreamReader reader = upstreamAdapter.streamReader();
            ProtocolStreamWriter writer = inbound.streamWriter(request);
            DataBufferFactory buffers = DefaultDataBufferFactory.sharedInstance;

            return upstreamBody
                    .concatMap(buffer -> {
                        byte[] bytes = new byte[buffer.readableByteCount()];
                        buffer.read(bytes);
                        DataBufferUtils.release(buffer);
                        return Flux.fromIterable(decoder.feed(bytes));
                    })
                    .concatWith(Flux.defer(() -> Flux.fromIterable(decoder.finish())))
                    .concatMapIterable(reader::read)
                    .doOnNext(event -> {
                        if (event instanceof IrStreamEvent.UsageEvent usageEvent) {
                            usage.set(usageEvent.usage());
                        }
                    })
                    .concatMapIterable(writer::write)
                    .map(event -> encode(event, buffers))
                    .onErrorResume(error -> {
                        IrError irError = error instanceof GatewayException gateway
                                ? gateway.error()
                                : new IrError(
                                        IrErrorType.INTERNAL,
                                        null,
                                        "upstream stream failed",
                                        false,
                                        null);
                        return Flux.fromIterable(writer.write(
                                        new IrStreamEvent.ErrorEvent(irError)))
                                .map(event -> encode(event, buffers));
                    });
        });
    }

    private static DataBuffer encode(SseEvent event, DataBufferFactory buffers) {
        return buffers.wrap(SseEncoder.encode(event));
    }

    private Mono<IrRequest> parse(String body, ProtocolAdapter inbound) {
        return Mono.fromCallable(() -> inbound.readRequest(JsonSupport.parse(body)))
                .subscribeOn(Schedulers.boundedElastic());
    }
}
