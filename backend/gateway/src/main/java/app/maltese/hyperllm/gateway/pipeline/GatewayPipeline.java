package app.maltese.hyperllm.gateway.pipeline;

import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;
import app.maltese.hyperllm.common.archive.RetentionTier;
import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.gateway.archive.RequestArchiver;
import app.maltese.hyperllm.gateway.archive.StreamResponseAssembler;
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
import app.maltese.hyperllm.protocol.adapter.StreamWriteContext;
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
import app.maltese.hyperllm.protocol.sse.SseFrameConsumer;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.DisposableBean;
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

import java.io.ByteArrayOutputStream;
import java.math.BigDecimal;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.BiFunction;
import java.util.function.Consumer;
import java.util.function.Supplier;

@Service
public class GatewayPipeline implements DisposableBean {

    private static final Logger log = LoggerFactory.getLogger(GatewayPipeline.class);
    private static final int ARCHIVE_LOG_THREADS = 2;
    private static final int ARCHIVE_LOG_QUEUE_CAPACITY = 16384;

    private final ApiKeyAuthenticator authenticator;
    private final GatewaySnapshotStore snapshots;
    private final RouteSelector routes;
    private final ProtocolAdapterRegistry adapters;
    private final UpstreamClient upstream;
    private final BillingService billing;
    private final RequestLogPublisher requestLogs;
    private final RequestArchiver archiver;
    private final GatewayRuntimeProperties runtime;
    private final ExecutorService archiveLogExecutor;
    private final AtomicLong droppedArchiveCount = new AtomicLong();

    public GatewayPipeline(
            ApiKeyAuthenticator authenticator,
            GatewaySnapshotStore snapshots,
            RouteSelector routes,
            ProtocolAdapterRegistry adapters,
            UpstreamClient upstream,
            BillingService billing,
            RequestLogPublisher requestLogs,
            RequestArchiver archiver,
            GatewayRuntimeProperties runtime
    ) {
        this.authenticator = authenticator;
        this.snapshots = snapshots;
        this.routes = routes;
        this.adapters = adapters;
        this.upstream = upstream;
        this.billing = billing;
        this.requestLogs = requestLogs;
        this.archiver = archiver;
        this.runtime = runtime;
        AtomicInteger workerSeq = new AtomicInteger(1);
        this.archiveLogExecutor = new ThreadPoolExecutor(
                ARCHIVE_LOG_THREADS,
                ARCHIVE_LOG_THREADS,
                0L,
                TimeUnit.MILLISECONDS,
                new ArrayBlockingQueue<>(ARCHIVE_LOG_QUEUE_CAPACITY),
                runnable -> {
                    Thread thread = new Thread(
                            runnable, "gateway-archive-log-" + workerSeq.getAndIncrement());
                    thread.setDaemon(true);
                    return thread;
                },
                new ThreadPoolExecutor.AbortPolicy());
    }

    @Override
    public void destroy() {
        archiveLogExecutor.shutdown();
        try {
            if (!archiveLogExecutor.awaitTermination(10, TimeUnit.SECONDS)) {
                archiveLogExecutor.shutdownNow();
            }
        } catch (InterruptedException e) {
            archiveLogExecutor.shutdownNow();
            Thread.currentThread().interrupt();
        }
    }

    public Mono<ResponseEntity<Flux<DataBuffer>>> handle(
            Protocol inboundProtocol,
            byte[] body,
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
                    RetentionTier tier = RetentionTier.resolve(principal.zdrEnabled(), false);
                    AtomicReference<CompletableFuture<ArchivePointer>> reqArchiveRef =
                            new AtomicReference<>();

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
                                        .flatMap(hold -> {
                                            if (request.stream()) {
                                                return stream(inbound, inboundWire, body, request,
                                                        principal, tier, selected, requestId, hold,
                                                        occurredAt, startedNs, logged, reqArchiveRef);
                                            }
                                            CompletableFuture<ArchivePointer> reqFuture =
                                                    submitRequestArchive(tier, body);
                                            reqArchiveRef.set(reqFuture);
                                            return nonStreaming(inbound, inboundWire,
                                                    body.length + 1024, reqFuture, request,
                                                    principal, selected, requestId, hold,
                                                    features, Set.of(), 1,
                                                    occurredAt, startedNs, selectedRef, logged);
                                        });
                            })
                            .doOnError(error -> {
                                CompletableFuture<ArchivePointer> reqFuture = reqArchiveRef.get();
                                if (reqFuture == null) {
                                    reqFuture = submitRequestArchive(tier, body);
                                }
                                emitErrorLog(
                                        logged,
                                        requestId,
                                        occurredAt,
                                        startedNs,
                                        principal,
                                        inboundWire,
                                        reqFuture,
                                        modelRef.get(),
                                        streamRef.get(),
                                        selectedRef.get(),
                                        null,
                                        error);
                            });
                });
    }

    private Mono<ResponseEntity<Flux<DataBuffer>>> nonStreaming(
            ProtocolAdapter inbound,
            String inboundWire,
            int estimatedOutboundBytes,
            CompletableFuture<ArchivePointer> requestArchiveFuture,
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
        return upstream.request(selected, request, upstreamAdapter, estimatedOutboundBytes)
                .flatMap(wire -> {
                    IrResponse response = upstreamAdapter.readResponse(wire);
                    IrResponse normalized = ResponseNormalizer.normalize(
                            response, request, request.model());
                    byte[] bytes = JsonSupport.writeBytes(inbound.writeResponse(normalized));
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
                                        requestArchiveFuture,
                                        request.model(),
                                        false,
                                        selected,
                                        elapsed,
                                        elapsed,
                                        settlement,
                                        () -> StreamResponseAssembler.fromResponse(
                                                normalized, new String(bytes, StandardCharsets.UTF_8)));
                            })
                            .thenReturn(ResponseEntity.ok()
                                    .contentType(MediaType.APPLICATION_JSON)
                                    .contentLength(bytes.length)
                                    .body(Flux.just(encoded)));
                })
                .onErrorResume(error -> retryOrFail(
                        error, inbound, inboundWire, estimatedOutboundBytes, requestArchiveFuture,
                        request, principal, selected, requestId,
                        hold, features, excluded, attempt, occurredAt, startedNs, selectedRef, logged));
    }

    private Mono<ResponseEntity<Flux<DataBuffer>>> retryOrFail(
            Throwable error,
            ProtocolAdapter inbound,
            String inboundWire,
            int estimatedOutboundBytes,
            CompletableFuture<ArchivePointer> requestArchiveFuture,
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
                        inbound, inboundWire, estimatedOutboundBytes, requestArchiveFuture,
                        request, principal, next, requestId, hold,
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
            byte[] requestBody,
            IrRequest request,
            ApiKeyPrincipal principal,
            RetentionTier tier,
            SelectedRoute selected,
            UUID requestId,
            BillingService.Hold hold,
            Instant occurredAt,
            long startedNs,
            AtomicBoolean logged,
            AtomicReference<CompletableFuture<ArchivePointer>> reqArchiveRef
    ) {
        ProtocolAdapter upstreamAdapter = adapters.get(
                app.maltese.hyperllm.gateway.error.Protocols.fromUpstream(
                        selected.providerModel().protocol()));
        String model = request.model();
        StreamWriteContext streamContext = StreamWriteContext.from(request);
        AtomicReference<IrUsage> usage = new AtomicReference<>();
        AtomicLong ttftMs = new AtomicLong(-1L);
        AtomicReference<Throwable> streamError = new AtomicReference<>();
        StreamResponseAssembler assembler = archiver.isEnabled()
                ? new StreamResponseAssembler()
                : null;

        Flux<DataBuffer> bodyStream = upstream.stream(
                selected, request, upstreamAdapter, requestBody.length + 1024);
        // Submit raw requestBody immediately after outbound serialization so the bundler
        // compresses & frees the 400KB byte[] within <=50ms instead of retaining it across the stream.
        CompletableFuture<ArchivePointer> requestArchiveFuture =
                submitRequestArchive(tier, requestBody);
        reqArchiveRef.set(requestArchiveFuture);

        Flux<DataBuffer> encoded = encodeStream(
                bodyStream, upstreamAdapter, inbound, streamContext, usage, streamError, assembler)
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
                                requestArchiveFuture,
                                model,
                                true,
                                selected,
                                assembler,
                                err);
                        return billing.release(principal, requestId)
                                .onErrorResume(releaseError -> {
                                    log.warn("Failed to release hold after stream error for request {}: {}",
                                            requestId, releaseError.getMessage());
                                    return Mono.empty();
                                })
                                .thenMany(Flux.empty());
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
                                        requestArchiveFuture,
                                        model,
                                        true,
                                        selected,
                                        firstToken,
                                        duration,
                                        settlement,
                                        () -> assembler == null ? null : assembler.build(null));
                            })
                            .onErrorResume(settleError -> {
                                log.error("Failed to settle hold after committed stream for request {}: {}",
                                        requestId, settleError.getMessage());
                                return Mono.empty();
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
                            requestArchiveFuture,
                            model,
                            true,
                            selected,
                            assembler,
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
                            requestArchiveFuture,
                            model,
                            selected,
                            assembler);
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
            StreamWriteContext streamContext,
            AtomicReference<IrUsage> usage,
            AtomicReference<Throwable> streamError,
            StreamResponseAssembler assembler
    ) {
        return Flux.defer(() -> {
            SseDecoder decoder = new SseDecoder();
            ProtocolStreamReader reader = upstreamAdapter.streamReader();
            ProtocolStreamWriter writer = inbound.streamWriter(streamContext);
            DataBufferFactory buffers = DefaultDataBufferFactory.sharedInstance;

            ByteArrayOutputStream outBuf = new ByteArrayOutputStream(512);
            byte[][] readBufHolder = new byte[][]{new byte[2048]};

            Consumer<IrStreamEvent> irConsumer = event -> {
                if (assembler != null) {
                    assembler.accept(event);
                }
                if (event instanceof IrStreamEvent.UsageEvent usageEvent) {
                    usage.set(usageEvent.usage());
                }
                writer.writeTo(event, outBuf);
            };
            SseFrameConsumer frameConsumer = (evName, data, off, len, id, retry) ->
                    reader.read(data, off, len, irConsumer);

            return upstreamBody
                    .<DataBuffer>handle((buffer, sink) -> {
                        int readable;
                        byte[] readBuf;
                        try {
                            readable = buffer.readableByteCount();
                            readBuf = readBufHolder[0];
                            if (readable > readBuf.length) {
                                readBuf = new byte[readable];
                                readBufHolder[0] = readBuf;
                            }
                            if (readable > 0) {
                                buffer.read(readBuf, 0, readable);
                            }
                        } finally {
                            DataBufferUtils.release(buffer);
                        }
                        if (readable == 0) {
                            return;
                        }
                        outBuf.reset();
                        decoder.feed(readBuf, 0, readable, frameConsumer);
                        if (outBuf.size() > 0) {
                            sink.next(buffers.wrap(outBuf.toByteArray()));
                        }
                    })
                    .concatWith(Mono.fromCallable(() -> {
                        outBuf.reset();
                        decoder.finish(frameConsumer);
                        return outBuf.size() > 0 ? buffers.wrap(outBuf.toByteArray()) : null;
                    }))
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
                        ByteArrayOutputStream errOut = new ByteArrayOutputStream(256);
                        writer.writeTo(new IrStreamEvent.ErrorEvent(irError), errOut);
                        return errOut.size() > 0
                                ? Mono.just(buffers.wrap(errOut.toByteArray()))
                                : Mono.empty();
                    });
        });
    }

    private void emitSuccessLog(
            AtomicBoolean logged,
            UUID requestId,
            Instant occurredAt,
            ApiKeyPrincipal principal,
            String inboundWire,
            CompletableFuture<ArchivePointer> requestArchiveFuture,
            String model,
            boolean stream,
            SelectedRoute selected,
            long ttftMs,
            long durationMs,
            BillingSettlementEvent settlement,
            Supplier<RequestArchivePayload.ArchivedResponse> archivedResponseSupplier
    ) {
        if (!logged.compareAndSet(false, true)) {
            return;
        }
        String upstreamWire = selected.providerModel().protocol().wireValue();
        boolean zdr = principal.zdrEnabled();
        RetentionTier tier = RetentionTier.resolve(zdr, false);
        dispatchArchiveAndLog(
                requestId,
                requestArchiveFuture,
                () -> new RequestArchivePayload(
                        requestId,
                        occurredAt,
                        principal.workspaceId(),
                        principal.projectId(),
                        principal.apiKeyId(),
                        model,
                        inboundWire,
                        upstreamWire,
                        stream,
                        zdr,
                        false,
                        tier.wireValue(),
                        200,
                        RequestLogEvent.OUTCOME_SUCCESS,
                        null,
                        null,
                        archivedResponseSupplier.get()),
                (reqPtr, metaPtr) -> buildLogEvent(
                        requestId,
                        occurredAt,
                        principal,
                        inboundWire,
                        upstreamWire,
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
                        zdr,
                        tier,
                        reqPtr,
                        metaPtr));
    }

    private void emitErrorLog(
            AtomicBoolean logged,
            UUID requestId,
            Instant occurredAt,
            long startedNs,
            ApiKeyPrincipal principal,
            String inboundWire,
            CompletableFuture<ArchivePointer> requestArchiveFuture,
            String model,
            boolean stream,
            SelectedRoute selected,
            StreamResponseAssembler assembler,
            Throwable error
    ) {
        if (!logged.compareAndSet(false, true)) {
            return;
        }
        int statusCode = 500;
        String errorType = "internal";
        String errorMessage = error.getMessage();
        if (error instanceof GatewayException gateway) {
            statusCode = gateway.httpStatus();
            errorType = gateway.error().type().name().toLowerCase(Locale.ROOT);
            errorMessage = gateway.error().message();
        } else if (error instanceof IllegalArgumentException) {
            statusCode = 400;
            errorType = "invalid_request";
        }
        long duration = elapsedMs(startedNs);
        String resolvedModel = model == null || model.isBlank() ? "unknown" : model;
        String upstreamWire = selected == null ? null : selected.providerModel().protocol().wireValue();
        boolean zdr = principal.zdrEnabled();
        RetentionTier tier = RetentionTier.resolve(zdr, false);
        String finalErrorMessage = errorMessage;
        UUID providerId = selected == null ? null : selected.provider().id();
        String upstreamModel = selected == null ? null : selected.providerModel().upstreamModel();
        String finalErrorType = errorType;
        int finalStatusCode = statusCode;
        dispatchArchiveAndLog(
                requestId,
                requestArchiveFuture,
                () -> new RequestArchivePayload(
                        requestId,
                        occurredAt,
                        principal.workspaceId(),
                        principal.projectId(),
                        principal.apiKeyId(),
                        resolvedModel,
                        inboundWire,
                        upstreamWire,
                        stream,
                        zdr,
                        false,
                        tier.wireValue(),
                        finalStatusCode,
                        RequestLogEvent.OUTCOME_ERROR,
                        finalErrorType,
                        null,
                        assembler != null
                                ? assembler.build(finalErrorMessage)
                                : new RequestArchivePayload.ArchivedResponse(
                                        null, null, java.util.List.of(), null, finalErrorMessage, null)),
                (reqPtr, metaPtr) -> buildLogEvent(
                        requestId,
                        occurredAt,
                        principal,
                        inboundWire,
                        upstreamWire,
                        resolvedModel,
                        providerId,
                        upstreamModel,
                        stream,
                        finalStatusCode,
                        RequestLogEvent.OUTCOME_ERROR,
                        finalErrorType,
                        duration,
                        duration,
                        0,
                        0,
                        0,
                        0,
                        null,
                        BigDecimal.ZERO,
                        zdr,
                        tier,
                        reqPtr,
                        metaPtr));
    }

    private void emitCanceledLog(
            AtomicBoolean logged,
            UUID requestId,
            Instant occurredAt,
            long startedNs,
            long ttft,
            ApiKeyPrincipal principal,
            String inboundWire,
            CompletableFuture<ArchivePointer> requestArchiveFuture,
            String model,
            SelectedRoute selected,
            StreamResponseAssembler assembler
    ) {
        if (!logged.compareAndSet(false, true)) {
            return;
        }
        long duration = elapsedMs(startedNs);
        long firstToken = ttft >= 0 ? ttft : duration;
        String upstreamWire = selected.providerModel().protocol().wireValue();
        boolean zdr = principal.zdrEnabled();
        RetentionTier tier = RetentionTier.resolve(zdr, false);
        dispatchArchiveAndLog(
                requestId,
                requestArchiveFuture,
                () -> new RequestArchivePayload(
                        requestId,
                        occurredAt,
                        principal.workspaceId(),
                        principal.projectId(),
                        principal.apiKeyId(),
                        model,
                        inboundWire,
                        upstreamWire,
                        true,
                        zdr,
                        false,
                        tier.wireValue(),
                        499,
                        RequestLogEvent.OUTCOME_CANCELED,
                        "cancelled",
                        null,
                        assembler != null
                                ? assembler.build("client canceled")
                                : new RequestArchivePayload.ArchivedResponse(
                                        null, null, java.util.List.of(), null, "client canceled", null)),
                (reqPtr, metaPtr) -> buildLogEvent(
                        requestId,
                        occurredAt,
                        principal,
                        inboundWire,
                        upstreamWire,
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
                        zdr,
                        tier,
                        reqPtr,
                        metaPtr));
    }

    private CompletableFuture<ArchivePointer> submitRequestArchive(
            RetentionTier tier,
            byte[] requestBody
    ) {
        if (!archiver.isEnabled() || requestBody == null || requestBody.length == 0) {
            return CompletableFuture.completedFuture(null);
        }
        try {
            CompletableFuture<ArchivePointer> future = archiver.archiveRequestBody(tier, requestBody);
            return future == null ? CompletableFuture.completedFuture(null) : future;
        } catch (RuntimeException e) {
            log.warn("Failed submitting request body archive: {}", e.getMessage());
            return CompletableFuture.completedFuture(null);
        }
    }

    private void dispatchArchiveAndLog(
            UUID requestId,
            CompletableFuture<ArchivePointer> requestArchiveFuture,
            Supplier<RequestArchivePayload> metadataPayloadSupplier,
            BiFunction<ArchivePointer, ArchivePointer, RequestLogEvent> eventFactory
    ) {
        try {
            archiveLogExecutor.execute(() -> {
                if (!archiver.isEnabled()) {
                    publishRequestLogSafe(requestId, eventFactory, null, null);
                    return;
                }
                CompletableFuture<ArchivePointer> safeReq = safeArchiveFuture(
                        requestId, "request body", requestArchiveFuture);
                CompletableFuture<ArchivePointer> safeMeta;
                try {
                    CompletableFuture<ArchivePointer> metaFuture =
                            archiver.archiveMetadata(metadataPayloadSupplier.get());
                    safeMeta = safeArchiveFuture(requestId, "metadata", metaFuture);
                } catch (RuntimeException e) {
                    log.warn("Failed archiving metadata for request {}: {}", requestId, e.getMessage());
                    safeMeta = CompletableFuture.completedFuture(null);
                }

                if (safeReq.isDone() && safeMeta.isDone()) {
                    publishRequestLogSafe(
                            requestId, eventFactory, safeReq.getNow(null), safeMeta.getNow(null));
                } else {
                    safeReq.thenAcceptBothAsync(
                            safeMeta,
                            (reqPtr, metaPtr) -> publishRequestLogSafe(
                                    requestId, eventFactory, reqPtr, metaPtr),
                            archiveLogExecutor);
                }
            });
        } catch (RejectedExecutionException rejected) {
            long dropped = droppedArchiveCount.incrementAndGet();
            if (dropped == 1 || dropped % 100 == 0) {
                log.warn("Async archive/log queue full (dropped={} total); skipping archive for request {}",
                        dropped, requestId);
            }
            publishRequestLogSafe(requestId, eventFactory, null, null);
        }
    }

    private CompletableFuture<ArchivePointer> safeArchiveFuture(
            UUID requestId,
            String kind,
            CompletableFuture<ArchivePointer> future
    ) {
        if (future == null) {
            return CompletableFuture.completedFuture(null);
        }
        return future.handle((pointer, err) -> {
            if (err != null) {
                log.warn("Failed archiving {} for request {}: {}", kind, requestId, err.getMessage());
                return null;
            }
            return pointer;
        });
    }

    private void publishRequestLogSafe(
            UUID requestId,
            BiFunction<ArchivePointer, ArchivePointer, RequestLogEvent> eventFactory,
            ArchivePointer reqPtr,
            ArchivePointer metaPtr
    ) {
        try {
            requestLogs.publish(eventFactory.apply(reqPtr, metaPtr));
        } catch (RuntimeException e) {
            log.warn("Failed publishing request log {}: {}", requestId, e.getMessage());
        }
    }

    private static RequestLogEvent buildLogEvent(
            UUID requestId,
            Instant occurredAt,
            ApiKeyPrincipal principal,
            String inboundWire,
            String upstreamWire,
            String model,
            UUID providerId,
            String upstreamModel,
            boolean stream,
            int statusCode,
            String outcome,
            String errorType,
            long ttftMs,
            long durationMs,
            long inputTokens,
            long outputTokens,
            long cacheReadTokens,
            long cacheWriteTokens,
            String usageSource,
            BigDecimal amount,
            boolean zdr,
            RetentionTier tier,
            ArchivePointer reqPtr,
            ArchivePointer metaPtr
    ) {
        String bucket = metaPtr != null
                ? metaPtr.bucket()
                : (reqPtr != null ? reqPtr.bucket() : null);
        return new RequestLogEvent(
                requestId,
                occurredAt,
                principal.workspaceId(),
                principal.projectId(),
                principal.apiKeyId(),
                principal.walletId(),
                inboundWire,
                upstreamWire,
                model,
                providerId,
                upstreamModel,
                stream,
                statusCode,
                outcome,
                errorType,
                ttftMs,
                durationMs,
                inputTokens,
                outputTokens,
                cacheReadTokens,
                cacheWriteTokens,
                usageSource,
                amount,
                principal.currency().code(),
                zdr,
                false,
                tier.wireValue(),
                bucket,
                metaPtr == null ? null : metaPtr.key(),
                metaPtr == null ? 0L : metaPtr.offset(),
                metaPtr == null ? 0 : metaPtr.length(),
                metaPtr == null ? 0 : metaPtr.recordOffset(),
                metaPtr == null ? 0 : metaPtr.recordLength(),
                reqPtr == null ? null : reqPtr.key(),
                reqPtr == null ? 0L : reqPtr.offset(),
                reqPtr == null ? 0 : reqPtr.length(),
                reqPtr == null ? 0 : reqPtr.recordOffset(),
                reqPtr == null ? 0 : reqPtr.recordLength());
    }

    private Mono<IrRequest> parse(byte[] body, ProtocolAdapter inbound) {
        return Mono.fromCallable(() -> inbound.readRequest(body));
    }

    private static long elapsedMs(long startedNs) {
        return Math.max(0L, (System.nanoTime() - startedNs) / 1_000_000L);
    }

    private static String protocolWire(Protocol protocol) {
        return protocol.name().toLowerCase(Locale.ROOT);
    }
}
