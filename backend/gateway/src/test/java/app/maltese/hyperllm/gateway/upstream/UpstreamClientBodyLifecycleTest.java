package app.maltese.hyperllm.gateway.upstream;

import app.maltese.hyperllm.common.crypto.CredentialCipher;
import app.maltese.hyperllm.common.crypto.EncryptedSecret;
import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import app.maltese.hyperllm.gateway.routing.SelectedRoute;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;
import org.springframework.core.io.buffer.DataBufferUtils;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;
import reactor.test.StepVerifier;

import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;

class UpstreamClientBodyLifecycleTest {

    @Test
    void sendsExactContentLengthAndReusesCredentialCipherAcrossRequests() {
        AtomicReference<String> receivedAuth = new AtomicReference<>();
        AtomicReference<String> receivedContentLength = new AtomicReference<>();
        AtomicReference<String> receivedBody = new AtomicReference<>();

        DisposableServer server = HttpServer.create()
                .host("127.0.0.1")
                .port(0)
                .route(routes -> routes.post("/v1/chat/completions", (req, resp) ->
                        req.receive().aggregate().asString(StandardCharsets.UTF_8).flatMapMany(body -> {
                            receivedAuth.set(req.requestHeaders().get("Authorization"));
                            receivedContentLength.set(req.requestHeaders().get("Content-Length"));
                            receivedBody.set(body);
                            resp.header("Content-Type", "text/event-stream");
                            return resp.sendString(Mono.just("data: [DONE]\n\n"));
                        })))
                .bindNow();
        try {
            byte[] rawKey = new byte[32];
            for (int i = 0; i < rawKey.length; i++) {
                rawKey[i] = (byte) (i + 1);
            }
            String keyBase64 = Base64.getEncoder().encodeToString(rawKey);
            EncryptedSecret secret = new CredentialCipher(rawKey, "v1").encrypt("sk-upstream-secret");
            EncryptedCredential credential = new EncryptedCredential(secret.ciphertext(), secret.keyVersion());

            GatewayRuntimeProperties runtime = new GatewayRuntimeProperties();
            runtime.setRequestTimeout(Duration.ofSeconds(5));
            UpstreamClient client = new UpstreamClient(keyBase64, "v1", runtime);
            ProtocolAdapter adapter = ProtocolAdapterRegistry.defaults().get(Protocol.OPENAI_CHAT);
            SelectedRoute route = selectedRoute(server.port(), credential);

            for (int i = 0; i < 2; i++) {
                IrRequest req = adapter.readRequest(JsonSupport.parse("""
                        {"model":"upstream-model","stream":true,"max_tokens":16,"messages":[{"role":"user","content":"hello-%d"}]}
                        """.formatted(i)));
                StepVerifier.create(client.stream(route, req, adapter).doOnNext(DataBufferUtils::release))
                        .thenConsumeWhile(ignored -> true)
                        .verifyComplete();

                assertThat(receivedAuth.get()).isEqualTo("Bearer sk-upstream-secret");
                assertThat(receivedBody.get()).contains("hello-" + i);
                assertThat(receivedContentLength.get())
                        .isEqualTo(String.valueOf(receivedBody.get().getBytes(StandardCharsets.UTF_8).length));
            }
        } finally {
            server.disposeNow();
        }
    }

    private static SelectedRoute selectedRoute(int port, EncryptedCredential credential) {
        UUID providerId = UUID.randomUUID();
        UUID pmId = UUID.randomUUID();
        UUID dmId = UUID.randomUUID();
        UUID groupId = UUID.randomUUID();
        UUID routeId = UUID.randomUUID();
        Instant now = Instant.now();
        CurrencyCode usd = CurrencyCode.of("USD");
        PriceVersion price = new PriceVersion(
                UUID.randomUUID(), PriceScope.DOWNSTREAM, dmId, null, usd,
                Money.of("1", "USD"), Money.of("2", "USD"),
                Money.of("0.1", "USD"), Money.of("0.2", "USD"),
                now, now);
        return new SelectedRoute(
                new GatewaySnapshot.DownstreamModelView(
                        dmId, groupId, "bench", "Bench", ModelCapabilities.empty(), CatalogStatus.ACTIVE, price),
                new GatewaySnapshot.RouteView(routeId, dmId, pmId, 0, 100, null, CatalogStatus.ACTIVE),
                new GatewaySnapshot.ProviderModelView(
                        pmId, providerId, "upstream-model", UpstreamProtocol.OPENAI_CHAT,
                        ModelCapabilities.empty(), CatalogStatus.ACTIVE),
                new GatewaySnapshot.ProviderView(
                        providerId, "mock", URI.create("http://127.0.0.1:" + port + "/v1"),
                        credential, CatalogStatus.ACTIVE),
                price);
    }
}
