package app.maltese.hyperllm.gateway.upstream;

import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import app.maltese.hyperllm.gateway.error.GatewayException;
import app.maltese.hyperllm.gateway.routing.SelectedRoute;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;
import org.springframework.core.io.buffer.DataBufferUtils;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;
import reactor.test.StepVerifier;

import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

class UpstreamClientReadTimeoutTest {

    @Test
    void midStreamIdleTriggersTimeoutWhileActiveChunksCompleteAndReusePool() {
        DisposableServer server = HttpServer.create()
                .host("127.0.0.1")
                .port(0)
                .route(routes -> routes.post("/v1/chat/completions", (req, resp) ->
                        req.receive().aggregate().asString().flatMapMany(body -> {
                            resp.header("Content-Type", "text/event-stream");
                            if (body.contains("stall")) {
                                return resp.sendString(Flux.concat(
                                        Mono.just("data: {\"id\":\"1\",\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"),
                                        Mono.delay(Duration.ofSeconds(2)).then(Mono.just("data: [DONE]\n\n"))
                                ));
                            }
                            return resp.sendString(Flux.just(
                                    "data: {\"id\":\"2\",\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n",
                                    "data: {\"id\":\"2\",\"choices\":[{\"delta\":{\"content\":\"b\"}}]}\n\n",
                                    "data: [DONE]\n\n"
                            ).delayElements(Duration.ofMillis(70)));
                        })))
                .bindNow();
        try {
            GatewayRuntimeProperties runtime = new GatewayRuntimeProperties();
            runtime.setRequestTimeout(Duration.ofMillis(200));
            runtime.setUpstreamMaxConnections(2);
            UpstreamClient client = new UpstreamClient("", "v1", runtime);
            ProtocolAdapter adapter = ProtocolAdapterRegistry.defaults().get(Protocol.OPENAI_CHAT);
            SelectedRoute route = selectedRoute(server.port());

            // 1. Mid-stream stall > 200ms must fail with TIMEOUT
            StepVerifier.create(client.stream(route, streamingRequest(adapter, "stall"), adapter)
                            .doOnNext(DataBufferUtils::release))
                    .expectNextCount(1)
                    .expectErrorSatisfies(error -> {
                        assertThat(error).isInstanceOf(GatewayException.class);
                        GatewayException gw = (GatewayException) error;
                        assertThat(gw.error().type()).isEqualTo(IrErrorType.TIMEOUT);
                        assertThat(gw.httpStatus()).isEqualTo(504);
                    })
                    .verify(Duration.ofSeconds(2));

            // 2. Active stream with total duration > 200ms (3 x 70ms = 210ms) but chunk gap < 200ms succeeds,
            //    and a follow-up request after idle > 250ms also succeeds (handler removed after response).
            for (int i = 0; i < 2; i++) {
                StringBuilder collected = new StringBuilder();
                StepVerifier.create(client.stream(route, streamingRequest(adapter, "ok"), adapter)
                                .map(buf -> {
                                    byte[] bytes = new byte[buf.readableByteCount()];
                                    buf.read(bytes);
                                    DataBufferUtils.release(buf);
                                    return new String(bytes, StandardCharsets.UTF_8);
                                }))
                        .thenConsumeWhile(chunk -> {
                            collected.append(chunk);
                            return true;
                        })
                        .verifyComplete();
                assertThat(collected.toString()).contains("[DONE]");
                if (i == 0) {
                    Thread.sleep(260);
                }
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new AssertionError(e);
        } finally {
            server.disposeNow();
        }
    }

    private static IrRequest streamingRequest(ProtocolAdapter adapter, String text) {
        return adapter.readRequest(JsonSupport.parse("""
                {"model":"upstream-model","stream":true,"max_tokens":16,"messages":[{"role":"user","content":"%s"}]}
                """.formatted(text)));
    }

    private static SelectedRoute selectedRoute(int port) {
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
                        null, CatalogStatus.ACTIVE),
                price);
    }
}
