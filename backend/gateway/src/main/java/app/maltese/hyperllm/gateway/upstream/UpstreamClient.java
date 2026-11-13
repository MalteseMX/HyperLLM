package app.maltese.hyperllm.gateway.upstream;

import app.maltese.hyperllm.common.crypto.CredentialCipher;
import app.maltese.hyperllm.common.crypto.EncryptedSecret;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.error.Protocols;
import app.maltese.hyperllm.gateway.routing.SelectedRoute;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import io.netty.channel.ChannelOption;
import io.netty.handler.timeout.ReadTimeoutException;
import io.netty.handler.timeout.ReadTimeoutHandler;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.core.io.buffer.DefaultDataBufferFactory;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Service;
import org.springframework.web.reactive.function.BodyInserters;
import org.springframework.web.reactive.function.client.WebClient;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.netty.http.client.HttpClient;
import reactor.netty.resources.ConnectionProvider;
import tools.jackson.databind.JsonNode;

import java.net.URI;
import java.nio.ByteBuffer;
import java.time.Duration;
import java.util.Base64;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;

@Service
public class UpstreamClient {

    private static final String READ_TIMEOUT_HANDLER = "hyperllm.upstream.readTimeout";
    private static final int DEFAULT_ESTIMATED_BODY_BYTES = 4096;

    private final WebClient webClient;
    private final String credentialKey;
    private final CredentialCipher credentialCipher;

    public UpstreamClient(
            @Value("${hyperllm.credentials.key:}") String credentialKey,
            @Value("${hyperllm.credentials.key-version:v1}") String credentialKeyVersion,
            GatewayRuntimeProperties runtime
    ) {
        this.credentialKey = credentialKey;
        this.credentialCipher = initCipher(credentialKey, credentialKeyVersion);
        int maxConnections = Math.max(1, runtime.getUpstreamMaxConnections());
        Duration pendingAcquireTimeout = runtime.getUpstreamPendingAcquireTimeout() != null
                ? runtime.getUpstreamPendingAcquireTimeout()
                : Duration.ofSeconds(10);
        Duration responseTimeout = runtime.getRequestTimeout() != null
                ? runtime.getRequestTimeout()
                : Duration.ofSeconds(180);
        long readTimeoutMs = Math.max(1L, responseTimeout.toMillis());
        ConnectionProvider connections = ConnectionProvider.builder("gateway-upstream")
                .maxConnections(maxConnections)
                .pendingAcquireMaxCount(Math.max(maxConnections * 2, 1024))
                .pendingAcquireTimeout(pendingAcquireTimeout)
                .build();
        HttpClient httpClient = HttpClient.create(connections)
                .option(ChannelOption.TCP_NODELAY, true)
                .responseTimeout(responseTimeout)
                .doOnRequest((req, conn) -> {
                    conn.removeHandler(READ_TIMEOUT_HANDLER);
                    conn.addHandlerLast(
                            READ_TIMEOUT_HANDLER,
                            new ReadTimeoutHandler(readTimeoutMs, TimeUnit.MILLISECONDS));
                })
                .doAfterResponseSuccess((resp, conn) -> conn.removeHandler(READ_TIMEOUT_HANDLER));
        this.webClient = WebClient.builder()
                .clientConnector(new org.springframework.http.client.reactive.ReactorClientHttpConnector(httpClient))
                .build();
    }

    public Mono<JsonNode> request(
            SelectedRoute selected,
            IrRequest request,
            ProtocolAdapter upstreamAdapter
    ) {
        return request(selected, request, upstreamAdapter, DEFAULT_ESTIMATED_BODY_BYTES);
    }

    public Mono<JsonNode> request(
            SelectedRoute selected,
            IrRequest request,
            ProtocolAdapter upstreamAdapter,
            int estimatedBodyBytes
    ) {
        JsonSupport.ByteSlice body = JsonSupport.writeToSlice(
                estimatedBodyBytes, gen -> upstreamAdapter.writeRequest(request, gen));
        URI uri = URI.create(trimTrailingSlash(selected.provider().baseUrl().toString())
                + Protocols.path(Protocols.fromUpstream(selected.providerModel().protocol())));
        WebClient.RequestHeadersSpec<?> spec = webClient.post()
                .uri(uri)
                .contentType(MediaType.APPLICATION_JSON)
                .accept(MediaType.APPLICATION_JSON)
                .contentLength(body.length())
                .headers(headers -> applyHeaders(headers, selected))
                .body(BodyInserters.fromDataBuffers(oneShotBuffer(body.asByteBuffer())));

        return spec.exchangeToMono(response -> {
            if (response.statusCode().is2xxSuccessful()) {
                return response.bodyToMono(byte[].class)
                        .map(JsonSupport::parse);
            }
            return response.bodyToMono(byte[].class)
                    .defaultIfEmpty(new byte[0])
                    .map(errorBody -> {
                        IrError error = readError(upstreamAdapter, errorBody);
                        throw new GatewayException(error, response.statusCode().value());
                    });
        }).onErrorMap(
                error -> !(error instanceof GatewayException),
                error -> mapUpstreamError(error, "upstream request failed"));
    }

    public Flux<DataBuffer> stream(
            SelectedRoute selected,
            IrRequest request,
            ProtocolAdapter upstreamAdapter
    ) {
        return stream(selected, request, upstreamAdapter, DEFAULT_ESTIMATED_BODY_BYTES);
    }

    public Flux<DataBuffer> stream(
            SelectedRoute selected,
            IrRequest request,
            ProtocolAdapter upstreamAdapter,
            int estimatedBodyBytes
    ) {
        JsonSupport.ByteSlice body = JsonSupport.writeToSlice(
                estimatedBodyBytes, gen -> upstreamAdapter.writeRequest(request, gen));
        URI uri = URI.create(trimTrailingSlash(selected.provider().baseUrl().toString())
                + Protocols.path(Protocols.fromUpstream(selected.providerModel().protocol())));
        WebClient.RequestHeadersSpec<?> spec = webClient.post()
                .uri(uri)
                .contentType(MediaType.APPLICATION_JSON)
                .accept(MediaType.TEXT_EVENT_STREAM)
                .contentLength(body.length())
                .headers(headers -> applyHeaders(headers, selected))
                .body(BodyInserters.fromDataBuffers(oneShotBuffer(body.asByteBuffer())));

        return spec.exchangeToFlux(response -> {
            if (response.statusCode().is2xxSuccessful()) {
                return response.bodyToFlux(DataBuffer.class);
            }
            return response.bodyToMono(byte[].class)
                    .defaultIfEmpty(new byte[0])
                    .flatMapMany(errorBody -> {
                        IrError error = readError(upstreamAdapter, errorBody);
                        return Flux.error(new GatewayException(
                                error, response.statusCode().value()));
                    });
        }).onErrorMap(
                error -> !(error instanceof GatewayException),
                error -> mapUpstreamError(error, "upstream stream failed"));
    }

    private static GatewayException mapUpstreamError(Throwable error, String fallbackMessage) {
        if (hasCause(error, ReadTimeoutException.class)) {
            return GatewayException.of(IrErrorType.TIMEOUT, "upstream read timed out");
        }
        return GatewayException.upstream(fallbackMessage);
    }

    private static boolean hasCause(Throwable error, Class<? extends Throwable> type) {
        Throwable cursor = error;
        while (cursor != null) {
            if (type.isInstance(cursor)) {
                return true;
            }
            cursor = cursor.getCause();
        }
        return false;
    }

    private void applyHeaders(HttpHeaders headers, SelectedRoute selected) {
        EncryptedCredential credential = selected.provider().credential();
        if (credential == null) {
            return;
        }
        String secret = decrypt(credential);
        if (selected.providerModel().protocol() == UpstreamProtocol.ANTHROPIC_MESSAGES) {
            headers.set("x-api-key", secret);
            headers.set("anthropic-version", "2023-06-01");
        } else {
            headers.setBearerAuth(secret);
        }
    }

    private static Mono<DataBuffer> oneShotBuffer(ByteBuffer body) {
        AtomicReference<ByteBuffer> ref = new AtomicReference<>(body);
        return Mono.fromSupplier(() -> {
            ByteBuffer payload = ref.getAndSet(null);
            if (payload == null) {
                throw new IllegalStateException("outbound request body already consumed");
            }
            return DefaultDataBufferFactory.sharedInstance.wrap(payload);
        });
    }

    private static CredentialCipher initCipher(String credentialKey, String credentialKeyVersion) {
        if (credentialKey == null || credentialKey.isBlank()) {
            return null;
        }
        try {
            return new CredentialCipher(
                    Base64.getDecoder().decode(credentialKey), credentialKeyVersion);
        } catch (IllegalArgumentException ignored) {
            return null;
        }
    }

    private String decrypt(EncryptedCredential credential) {
        if (credentialKey == null || credentialKey.isBlank()) {
            throw GatewayException.internal("credential encryption key is not configured");
        }
        if (credentialCipher == null) {
            throw GatewayException.internal("could not decrypt provider credential");
        }
        try {
            return credentialCipher.decrypt(new EncryptedSecret(
                    credential.ciphertext(), credential.keyVersion()));
        } catch (IllegalArgumentException e) {
            throw GatewayException.internal("could not decrypt provider credential");
        }
    }

    private static IrError readError(ProtocolAdapter adapter, byte[] body) {
        try {
            JsonNode json = JsonSupport.parse(body);
            return adapter.readError(json);
        } catch (RuntimeException e) {
            return new IrError(
                    app.maltese.hyperllm.protocol.ir.IrErrorType.UPSTREAM_ERROR,
                    null,
                    "upstream returned an error",
                    false,
                    null);
        }
    }

    private static String trimTrailingSlash(String value) {
        return value.endsWith("/") ? value.substring(0, value.length() - 1) : value;
    }
}
