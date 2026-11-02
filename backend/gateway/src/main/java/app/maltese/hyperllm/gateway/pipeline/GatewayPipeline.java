package app.maltese.hyperllm.gateway.pipeline;

import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.gateway.auth.ApiKeyAuthenticator;
import app.maltese.hyperllm.gateway.auth.ApiKeyPrincipal;
import app.maltese.hyperllm.gateway.billing.BillingService;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.logging.RequestLogPublisher;
import app.maltese.hyperllm.gateway.routing.RequestFeatures;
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

import java.math.BigDecimal;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;

@Service
public class GatewayPipeline {

    private final ApiKeyAuthenticator authenticator;
    private final GatewaySnapshotStore snapshots;
    private final RouteSelector routes;
    private final ProtocolAdapterRegistry adapters;
    private final UpstreamClient upstream;
    private final BillingService billing;
    private final RequestLogPublisher requestLogs;
    private final GatewayRuntimeProperties runtime;

    public GatewayPipeline(
            ApiKeyAuthenticator authenticator,
            GatewaySnapshotStore snapshots,
            RouteSelector routes,
            ProtocolAdapterRegistry adapters,
            UpstreamClient upstream,
            BillingService billing,
            RequestLogPublisher requestLogs,
            GatewayRuntimeProperties runtime
    ) {
        this.authenticator = authenticator;
        this.snapshots = snapshots;
        this.routes = routes;
        this.adapters = adapters;
        this.upstream = upstream;
        this.billing = billing;
        this.requestLogs = requestLogs;
        this.runtime = runtime;
    }

    public Mono<ResponseEntity<Flux<DataBuffer>>> handle(
            Protocol inboundProtocol,
            String body,
            ServerWebExchange exchange
    ) {
        long startedNs = System.nanoTime();
        Instant occurredAt = Instant.now();
        UUID requestId = UUID.randomUUID();
        String inboundWire = protocolWire(inboundProtocol);
        ProtocolAdapter inbound = adapters.get(inboundProtocol);

        return authenticator.authenticate(exchange)
                .flatMap(principal -> {
                    AtomicReference<String> modelRef = new AtomicReference<>("unknown");
                    AtomicBoolean streamRef = new AtomicBoolean(false);
                    AtomicReference<SelectedRoute> selectedRef = new AtomicReference<>();
                    AtomicBoolean logged = new AtomicBoolean(false);

                    return parse(body, inbound)
                            .flatMap(request -> {
                                modelRef.set(request.model());
                                streamRef.set(request.stream());
                                RequestFeatures features = RequestFeatures.from(request);
                                SelectedRoute selected = routes.select(
                                        snapshots.current(), request.model(), features, Set.of());
                                selectedRef.set(selected);
                                return billing.reserve(
                                                principal, requestId, body, selected.price())
                                        .flatMap(hold -> request.stream()
                                                ? stream(inbound, inboundWire, request, principal,
                                                        selected, requestId, hold,
                                                        occurredAt, startedNs, logged)
                                                : nonStreaming(inbound, inboundWire, request, principal,
                                                        selected, requestId, hold,
                                                        features, Set.of(), 1,
                                                        occurredAt, startedNs, selectedRef, logged));
                            })
                            .doOnError(error -> emitErrorLog(
                                    logged,
                                    requestId,
                                    occurredAt,
                                    startedNs,
                                    principal,
                                    inboundWire,
                                    modelRef.get(),
                                    streamRef.get(),
                                    selectedRef.get(),
                                    error));
                });
    }

    private Mono<ResponseEntity<Flux<DataBuffer>>> nonStreaming(
            ProtocolAdapter inbound,
            String inboundWire,
            IrRequest request,
            ApiKeyPrincipal principal,
            SelectedRoute selected,
            UUID requestId,
            BillingService.Hold hold,
            RequestFeatures features,
            Set<UUID> excluded,
            int attempt,
            Instant occurredAt,
            long startedNs,
            AtomicReference<SelectedRoute> selectedRef,
            AtomicBoolean logged
    ) {
        selectedRef.set(selected);
        ProtocolAdapter upstreamAdapter = adapters.get(
                app.maltese.hyperllm.gateway.error.Protocols.fromUpstream(
                        selected.providerModel().protocol()));
        return upstream.request(selected, request, upstreamAdapter)
                .timeout(runtime.getRequestTimeout())
                .flatMap(wire -> {
                    IrResponse response = upstreamAdapter.readResponse(wire);
                    IrResponse normalized = ResponseNormalizer.normalize(
                            response, request, request.model());
                    byte[] bytes = JsonSupport.write(inbound.writeResponse(normalized))
                            .getBytes(StandardCharsets.UTF_8);
                    DataBuffer encoded = DefaultDataBufferFactory.sharedInstance.wrap(bytes);
                    long elapsed = elapsedMs(startedNs);
                    return billing.settle(
                                    principal,
                                    requestId,
                                    selected.price(),
                                    response.usage(),
                                    hold)
                            .doOnSuccess(settlement -> {
                                routes.success(selected);
                                routes.release(selected);
                                emitSuccessLog(
                                        logged,
                                        requestId,
                                        occurredAt,
                                        principal,
                                        inboundWire,
                                        request.model(),
                                        false,
                                        selected,
                                        elapsed,
                                        elapsed,
                                        settlement);
                            })
                            .thenReturn(ResponseEntity.ok()
                                    .contentType(MediaType.APPLICATION_JSON)
                                    .body(Flux.just(encoded)));
                })
                .onErrorResume(error -> retryOrFail(
                        error, inbound, inboundWire, request, principal, selected, requestId,
                        hold, features, excluded, attempt, occurredAt, startedNs, selectedRef, logged));
    }

    private Mono<ResponseEntity<Flux<DataBuffer>>> retryOrFail(
            Throwable error,
            ProtocolAdapter inbound,
            String inboundWire,
            IrRequest request,
            ApiKeyPrincipal principal,
            SelectedRoute selected,
            UUID requestId,
            BillingService.Hold hold,
            RequestFeatures features,
            Set<UUID> excluded,
            int attempt,
            Instant occurredAt,
            long startedNs,
            AtomicReference<SelectedRoute> selectedRef,
            AtomicBoolean logged
    ) {
        routes.failure(selected);
        routes.release(selected);

        boolean retryable = error instanceof GatewayException gateway
                && gateway.error().retryable();
        if (retryable && attempt < runtime.getMaxUpstreamAttempts()) {
            Set<UUID> nextExcluded = new HashSet<>(excluded);
            nextExcluded.add(selected.route().id());
            try {
                SelectedRoute next = routes.select(
                        snapshots.current(), request.model(), features, nextExcluded);
                return nonStreaming(
                        inbound, inboundWire, request, principal, next, requestId, hold,
                        features, nextExcluded, attempt + 1, occurredAt, startedNs, selectedRef, logged);
            } catch (GatewayException ignored) {
                // fall through to the final error
            }
        }
        return billing.release(principal, requestId)
                .then(Mono.error(error));
    }

    private Mono<ResponseEntity<Flux<DataBuffer>>> stream(
            ProtocolAdapter inbound,
            String inboundWire,
            IrRequest request,
            ApiKeyPrincipal principal,
            SelectedRoute selected,
            UUID requestId,
            BillingService.Hold hold,
            Instant occurredAt,
            long startedNs,
            AtomicBoolean logged
    ) {
        ProtocolAdapter upstreamAdapter = adapters.get(
                app.maltese.hyperllm.gateway.error.Protocols.fromUpstream(
                        selected.providerModel().protocol()));
        AtomicReference<IrUsage> usage = new AtomicReference<>();
        AtomicLong ttftMs = new AtomicLong(-1L);
        AtomicReference<Throwable> streamError = new AtomicReference<>();

        Flux<DataBuffer> bodyStream = upstream.stream(selected, request, upstreamAdapter)
                .timeout(runtime.getRequestTimeout());

        Flux<DataBuffer> encoded = encodeStream(
                bodyStream, upstreamAdapter, inbound, request, usage, streamError)
                .doOnNext(ignored -> ttftMs.compareAndSet(-1L, elapsedMs(startedNs)))
                .concatWith(Flux.defer(() -> {
                    Throwable err = streamError.get();
                    if (err != null) {
                        routes.failure(selected);
                        emitErrorLog(
                                logged,
                                requestId,
                                occurredAt,
                                startedNs,
                                principal,
                                inboundWire,
                                request.model(),
                                true,
                                selected,
                                err);
                        return billing.release(principal, requestId).thenMany(Flux.empty());
                    }
                    return billing.settle(
                                    principal,
                                    requestId,
                                    selected.price(),
                                    usage.get(),
                                    hold)
                            .doOnSuccess(settlement -> {
                                long duration = elapsedMs(startedNs);
                                long firstToken = ttftMs.get() >= 0 ? ttftMs.get() : duration;
                                emitSuccessLog(
                                        logged,
                                        requestId,
                                        occurredAt,
                                        principal,
                                        inboundWire,
                                        request.model(),
                                        true,
                                        selected,
                                        firstToken,
                                        duration,
                                        settlement);
                            })
                            .thenMany(Flux.empty());
                }))
                .doOnComplete(() -> {
                    if (streamError.get() == null) {
                        routes.success(selected);
                    }
                })
                .doOnError(error -> {
                    routes.failure(selected);
                    emitErrorLog(
                            logged,
                            requestId,
                            occurredAt,
                            startedNs,
                            principal,
                            inboundWire,
                            request.model(),
                            true,
                            selected,
                            error);
                })
                .doFinally(ignored -> routes.release(selected))
                .doOnCancel(() -> {
                    emitCanceledLog(
                            logged,
                            requestId,
                            occurredAt,
                            startedNs,
                            ttftMs.get(),
                            principal,
                            inboundWire,
                            request.model(),
                            selected);
                    billing.release(principal, requestId).subscribe();
                });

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
            AtomicReference<IrUsage> usage,
            AtomicReference<Throwable> streamError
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
                        streamError.set(error);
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

    private void emitSuccessLog(
            AtomicBoolean logged,
            UUID requestId,
            Instant occurredAt,
            ApiKeyPrincipal principal,
            String inboundWire,
            String model,
            boolean stream,
            SelectedRoute selected,
            long ttftMs,
            long durationMs,
            BillingSettlementEvent settlement
    ) {
        if (!logged.compareAndSet(false, true)) {
            return;
        }
        requestLogs.publish(new RequestLogEvent(
                requestId,
                occurredAt,
                principal.workspaceId(),
                principal.projectId(),
                principal.apiKeyId(),
                principal.walletId(),
                inboundWire,
                selected.providerModel().protocol().wireValue(),
                model,
                selected.provider().id(),
                selected.providerModel().upstreamModel(),
                stream,
                200,
                RequestLogEvent.OUTCOME_SUCCESS,
                null,
                ttftMs,
                durationMs,
                settlement.inputTokens(),
                settlement.outputTokens(),
                settlement.cacheReadTokens(),
                settlement.cacheWriteTokens(),
                settlement.usageSource(),
                settlement.amount(),
                principal.currency().code()));
    }

    private void emitErrorLog(
            AtomicBoolean logged,
            UUID requestId,
            Instant occurredAt,
            long startedNs,
            ApiKeyPrincipal principal,
            String inboundWire,
            String model,
            boolean stream,
            SelectedRoute selected,
            Throwable error
    ) {
        if (!logged.compareAndSet(false, true)) {
            return;
        }
        int statusCode = 500;
        String errorType = "internal";
        if (error instanceof GatewayException gateway) {
            statusCode = gateway.httpStatus();
            errorType = gateway.error().type().name().toLowerCase(Locale.ROOT);
        } else if (error instanceof IllegalArgumentException) {
            statusCode = 400;
            errorType = "invalid_request";
        }
        long duration = elapsedMs(startedNs);
        requestLogs.publish(new RequestLogEvent(
                requestId,
                occurredAt,
                principal.workspaceId(),
                principal.projectId(),
                principal.apiKeyId(),
                principal.walletId(),
                inboundWire,
                selected == null ? null : selected.providerModel().protocol().wireValue(),
                model == null || model.isBlank() ? "unknown" : model,
                selected == null ? null : selected.provider().id(),
                selected == null ? null : selected.providerModel().upstreamModel(),
                stream,
                statusCode,
                RequestLogEvent.OUTCOME_ERROR,
                errorType,
                duration,
                duration,
                0,
                0,
                0,
                0,
                null,
                BigDecimal.ZERO,
                principal.currency().code()));
    }

    private void emitCanceledLog(
            AtomicBoolean logged,
            UUID requestId,
            Instant occurredAt,
            long startedNs,
            long ttft,
            ApiKeyPrincipal principal,
            String inboundWire,
            String model,
            SelectedRoute selected
    ) {
        if (!logged.compareAndSet(false, true)) {
            return;
        }
        long duration = elapsedMs(startedNs);
        long firstToken = ttft >= 0 ? ttft : duration;
        requestLogs.publish(new RequestLogEvent(
                requestId,
                occurredAt,
                principal.workspaceId(),
                principal.projectId(),
                principal.apiKeyId(),
                principal.walletId(),
                inboundWire,
                selected.providerModel().protocol().wireValue(),
                model,
                selected.provider().id(),
                selected.providerModel().upstreamModel(),
                true,
                499,
                RequestLogEvent.OUTCOME_CANCELED,
                "cancelled",
                firstToken,
                duration,
                0,
                0,
                0,
                0,
                null,
                BigDecimal.ZERO,
                principal.currency().code()));
    }

    private static DataBuffer encode(SseEvent event, DataBufferFactory buffers) {
        return buffers.wrap(SseEncoder.encode(event));
    }

    private Mono<IrRequest> parse(String body, ProtocolAdapter inbound) {
        return Mono.fromCallable(() -> inbound.readRequest(JsonSupport.parse(body)))
                .subscribeOn(Schedulers.boundedElastic());
    }

    private static long elapsedMs(long startedNs) {
        return Math.max(0L, (System.nanoTime() - startedNs) / 1_000_000L);
    }

    private static String protocolWire(Protocol protocol) {
        return protocol.name().toLowerCase(Locale.ROOT);
    }
}
