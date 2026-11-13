package app.maltese.hyperllm.gateway;

import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.ArchiveStore;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;
import app.maltese.hyperllm.common.archive.RetentionTier;
import app.maltese.hyperllm.common.archive.SegmentArchiveBundler;
import app.maltese.hyperllm.common.crypto.ApiKeyGenerator;
import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.gateway.archive.RequestArchiver;
import app.maltese.hyperllm.domain.apikey.ApiKeyRepository;
import app.maltese.hyperllm.domain.apikey.NewApiKey;
import app.maltese.hyperllm.domain.billing.NewWallet;
import app.maltese.hyperllm.domain.billing.UsageSource;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.gateway.billing.BillingEventPublisher;
import app.maltese.hyperllm.gateway.logging.RequestLogPublisher;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.DownstreamModel;
import app.maltese.hyperllm.domain.catalog.ModelGroup;
import app.maltese.hyperllm.domain.catalog.Provider;
import app.maltese.hyperllm.domain.catalog.ProviderModel;
import app.maltese.hyperllm.domain.catalog.Route;
import app.maltese.hyperllm.domain.catalog.RoutingStrategy;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.tenancy.NewProject;
import app.maltese.hyperllm.domain.tenancy.NewWorkspace;
import app.maltese.hyperllm.domain.tenancy.ProjectRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.gateway.snapshot.GatewaySnapshot;
import app.maltese.hyperllm.gateway.snapshot.SnapshotSource;
import io.netty.handler.codec.http.HttpHeaderNames;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Primary;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.context.annotation.Import;
import org.springframework.http.MediaType;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.reactive.server.WebTestClient;
import org.testcontainers.containers.GenericContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;
import tools.jackson.databind.JsonNode;

import java.net.URI;
import java.math.BigDecimal;
import java.sql.Timestamp;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(classes = GatewayApplication.class, webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@Import(GatewayChatNonStreamingTest.SnapshotFixture.class)
@Testcontainers
class GatewayChatNonStreamingTest {

    private static final UUID GROUP_ID =
            UUID.fromString("00000000-0000-0000-0000-000000000101");
    private static final UUID DOWNSTREAM_ID =
            UUID.fromString("00000000-0000-0000-0000-000000000102");
    private static final UUID PRICE_ID =
            UUID.fromString("00000000-0000-0000-0000-000000000103");
    private static final UUID RESPONSES_DOWNSTREAM_ID =
            UUID.fromString("00000000-0000-0000-0000-000000000104");
    private static final UUID ANTHROPIC_DOWNSTREAM_ID =
            UUID.fromString("00000000-0000-0000-0000-000000000105");

    private static final String UPSTREAM_RESPONSE = """
            {"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"upstream-model",
             "choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],
             "usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}
            """;

    private static final String UPSTREAM_RESPONSES = """
            {"id":"resp_1","object":"response","created_at":1,"model":"upstream-model",
             "status":"completed","output":[{"type":"message","id":"msg_1","status":"completed",
             "role":"assistant","content":[{"type":"output_text","text":"hello","annotations":[]}]}],
             "usage":{"input_tokens":10,"output_tokens":2,"total_tokens":12}}
            """;

    private static final String UPSTREAM_ANTHROPIC = """
            {"id":"msg_1","type":"message","role":"assistant","model":"upstream-model",
             "content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn",
             "stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":2}}
            """;

    private static final String UPSTREAM_STREAM = """
            data: {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"upstream-model","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}

            data: {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"upstream-model","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":null}]}

            data: {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"upstream-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

            data: [DONE]

            """;

    static final DisposableServer UPSTREAM = HttpServer.create()
            .host("127.0.0.1")
            .port(0)
            .handle((request, response) -> request.receive().asString()
                    .flatMap(body -> {
                        if (body.contains("\"stream\":true")) {
                            return response
                                    .header(HttpHeaderNames.CONTENT_TYPE, "text/event-stream")
                                    .sendString(Mono.just(UPSTREAM_STREAM))
                                    .then();
                        }
                        String path = request.uri();
                        String responseBody = path.endsWith("/v1/responses")
                                ? UPSTREAM_RESPONSES
                                : path.endsWith("/v1/messages")
                                ? UPSTREAM_ANTHROPIC
                                : UPSTREAM_RESPONSE;
                        return response
                                .header(HttpHeaderNames.CONTENT_TYPE, "application/json")
                                .sendString(Mono.just(responseBody))
                                .then();
                    }))
            .bindNow();

    @Container
    static final PostgreSQLContainer POSTGRES = new PostgreSQLContainer("postgres:18");

    @Container
    static final GenericContainer<?> REDIS = new GenericContainer<>("redis").withExposedPorts(6379);

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("spring.datasource.url", POSTGRES::getJdbcUrl);
        registry.add("spring.datasource.username", POSTGRES::getUsername);
        registry.add("spring.datasource.password", POSTGRES::getPassword);
        registry.add("spring.data.redis.host", REDIS::getHost);
        registry.add("spring.data.redis.port", () -> REDIS.getMappedPort(6379));
        registry.add("hyperllm.archive.enabled", () -> "false");
    }

    @AfterAll
    static void stopUpstream() {
        UPSTREAM.disposeNow();
    }

    @Autowired
    private WorkspaceRepository workspaces;
    @Autowired
    private ProjectRepository projects;
    @Autowired
    private WalletRepository wallets;
    @Autowired
    private ApiKeyRepository apiKeys;
    @Autowired
    private JdbcTemplate jdbc;
    @Autowired
    private ReactiveStringRedisTemplate redis;
    @Autowired
    private CapturingBillingEventPublisher billingEvents;
    @Autowired
    private CapturingRequestLogPublisher requestLogs;
    @Autowired
    private CapturingRequestArchiver archiver;
    @LocalServerPort
    private int port;

    private WebTestClient client;
    private String apiKey;
    private Wallet wallet;

    @BeforeEach
    void setUp() {
        billingEvents.clear();
        requestLogs.clear();
        client = WebTestClient.bindToServer()
                .baseUrl("http://localhost:" + port)
                .build();
        String suffix = UUID.randomUUID().toString();
        UUID workspaceId = workspaces.insert(new NewWorkspace("Acme", "acme-" + suffix)).id();
        projects.insert(new NewProject(workspaceId, "Default", "project-" + suffix));
        wallet = wallets.insert(new NewWallet(workspaceId, CurrencyCode.of("USD")));
        seedCatalog();
        redis.opsForValue().set(
                RedisKeys.of("local").walletAvailable(workspaceId),
                "100000000000000",
                Duration.ofHours(1)).block();
        var generated = ApiKeyGenerator.generate();
        apiKey = generated.plaintext();
        apiKeys.insert(new NewApiKey(
                workspaceId,
                projects.findByWorkspaceAndSlug(workspaceId, "project-" + suffix)
                        .orElseThrow().id(),
                "default",
                generated.prefix(),
                generated.hash(),
                null));
    }

    private void seedCatalog() {
        Instant now = Instant.now();
        jdbc.update("""
                insert into model_group (id, name, routing_strategy, status)
                values (?, 'smart', 'priority_weighted', 'active')
                on conflict (id) do nothing
                """, GROUP_ID);
        jdbc.update("""
                insert into downstream_model (id, model_group_id, name, display_name, status)
                values (?, ?, 'test-model', 'Test Model', 'active')
                on conflict (id) do nothing
                """, DOWNSTREAM_ID, GROUP_ID);
        jdbc.update("""
                insert into price_version
                    (id, scope, downstream_model_id, currency,
                     input_per_million, output_per_million,
                     cache_read_per_million, cache_write_per_million, effective_at)
                values (?, 'downstream', ?, 'USD', ?, ?, ?, ?, ?)
                on conflict (id) do nothing
                """, PRICE_ID, DOWNSTREAM_ID,
                new BigDecimal("1"), new BigDecimal("2"),
                new BigDecimal("0.1"), new BigDecimal("0.2"),
                Timestamp.from(now));
    }

    @Test
    void forwardsNonStreamingChatCompletion() {
        client.post().uri("/v1/chat/completions")
                .header("Authorization", "Bearer " + apiKey)
                .contentType(MediaType.APPLICATION_JSON)
                .bodyValue("""
                        {"model":"test-model","messages":[{"role":"user","content":"hi"}]}
                        """)
                .exchange()
                .expectStatus().isOk()
                .expectBody(JsonNode.class)
                .value(body -> {
                    assertThat(body.get("choices").get(0).get("message").get("content").asString())
                            .isEqualTo("hello");
                    assertThat(body.get("model").asString()).isEqualTo("test-model");
                });
        assertThat(billingEvents.eventsFor(wallet.id()))
                .anySatisfy(entry -> {
                    assertThat(entry.usageSource()).isEqualTo(UsageSource.UPSTREAM.wireValue());
                    assertThat(entry.inputTokens()).isEqualTo(10);
                });
        assertThat(awaitRequestLogs(wallet.workspaceId()))
                .anySatisfy(entry -> {
                    assertThat(entry.model()).isEqualTo("test-model");
                    assertThat(entry.stream()).isFalse();
                    assertThat(entry.outcome()).isEqualTo(RequestLogEvent.OUTCOME_SUCCESS);
                    assertThat(entry.statusCode()).isEqualTo(200);
                    assertThat(entry.inputTokens()).isEqualTo(10);
                    assertThat(entry.outputTokens()).isEqualTo(2);
                    assertThat(entry.zdr()).isFalse();
                    assertThat(entry.retentionTier()).isEqualTo(RetentionTier.STANDARD.wireValue());
                    assertThat(entry.archivePointer()).isNotNull();
                    assertThat(entry.requestArchivePointer()).isNotNull();
                    assertThat(entry.archiveKey()).startsWith("standard/");
                    assertThat(entry.requestArchiveKey()).startsWith("standard/");
                    RequestArchivePayload archived = archiver.read(
                            entry.requestArchivePointer(), entry.archivePointer());
                    assertThat(archived.requestBody()).contains("\"content\":\"hi\"");
                    assertThat(archived.response().text()).isEqualTo("hello");
                    assertThat(archived.response().rawBody()).contains("\"content\":\"hello\"");
                });
        assertThat(archiver.lastThreadName()).startsWith("gateway-archive-log-");
        assertThat(requestLogs.lastThreadName()).startsWith("gateway-archive-log-");
    }

    @Test
    void streamsChatCompletion() {
        client.post().uri("/v1/chat/completions")
                .header("Authorization", "Bearer " + apiKey)
                .contentType(MediaType.APPLICATION_JSON)
                .bodyValue("""
                        {"model":"test-model","stream":true,"messages":[{"role":"user","content":"hi"}]}
                        """)
                .exchange()
                .expectStatus().isOk()
                .expectHeader().contentTypeCompatibleWith(MediaType.TEXT_EVENT_STREAM)
                .expectBody(String.class)
                .value(body -> assertThat(body)
                        .contains("hello")
                        .contains("[DONE]"));
        assertThat(billingEvents.eventsFor(wallet.id()))
                .anySatisfy(entry -> {
                    assertThat(entry.usageSource()).isEqualTo(UsageSource.ESTIMATED.wireValue());
                    assertThat(entry.outputTokens()).isEqualTo(1000);
                });
        assertThat(awaitRequestLogs(wallet.workspaceId()))
                .anySatisfy(entry -> {
                    assertThat(entry.model()).isEqualTo("test-model");
                    assertThat(entry.stream()).isTrue();
                    assertThat(entry.outcome()).isEqualTo(RequestLogEvent.OUTCOME_SUCCESS);
                    assertThat(entry.outputTokens()).isEqualTo(1000);
                    assertThat(entry.ttftMs()).isGreaterThanOrEqualTo(0);
                    assertThat(entry.durationMs()).isGreaterThanOrEqualTo(entry.ttftMs());
                    assertThat(entry.archivePointer()).isNotNull();
                    assertThat(entry.requestArchivePointer()).isNotNull();
                    RequestArchivePayload archived = archiver.read(
                            entry.requestArchivePointer(), entry.archivePointer());
                    assertThat(archived.stream()).isTrue();
                    assertThat(archived.requestBody()).contains("\"content\":\"hi\"");
                    assertThat(archived.response().text()).isEqualTo("hello");
                    assertThat(archived.response().finishReason()).isEqualTo("stop");
                    assertThat(archived.response().rawBody()).isNull();
                });
        assertThat(archiver.lastThreadName()).startsWith("gateway-archive-log-");
        assertThat(requestLogs.lastThreadName()).startsWith("gateway-archive-log-");
    }

    @Test
    void archivesZdrWorkspaceUnderZdrPrefix() {
        String suffix = UUID.randomUUID().toString();
        UUID zdrWorkspaceId = workspaces.insert(new NewWorkspace("ZDR Org", "zdr-" + suffix, true)).id();
        UUID zdrProjectId = projects.insert(new NewProject(zdrWorkspaceId, "Default", "p-" + suffix)).id();
        wallets.insert(new NewWallet(zdrWorkspaceId, CurrencyCode.of("USD")));
        redis.opsForValue().set(
                RedisKeys.of("local").walletAvailable(zdrWorkspaceId),
                "100000000000000",
                Duration.ofHours(1)).block();
        var generated = ApiKeyGenerator.generate();
        apiKeys.insert(new NewApiKey(
                zdrWorkspaceId, zdrProjectId, "zdr-key", generated.prefix(), generated.hash(), null));

        client.post().uri("/v1/chat/completions")
                .header("Authorization", "Bearer " + generated.plaintext())
                .contentType(MediaType.APPLICATION_JSON)
                .bodyValue("""
                        {"model":"test-model","messages":[{"role":"user","content":"secret"}]}
                        """)
                .exchange()
                .expectStatus().isOk();

        assertThat(awaitRequestLogs(zdrWorkspaceId))
                .anySatisfy(entry -> {
                    assertThat(entry.zdr()).isTrue();
                    assertThat(entry.retentionTier()).isEqualTo(RetentionTier.ZDR.wireValue());
                    assertThat(entry.archiveKey()).startsWith("zdr/");
                    assertThat(entry.requestArchiveKey()).startsWith("zdr/");
                    RequestArchivePayload archived = archiver.read(
                            entry.requestArchivePointer(), entry.archivePointer());
                    assertThat(archived.zdr()).isTrue();
                    assertThat(archived.requestBody()).contains("secret");
                    assertThat(archived.response().text()).isEqualTo("hello");
                });
    }

    @Test
    void routesEveryInboundProtocolToEveryUpstreamProtocol() {
        for (String inbound : List.of("chat", "responses", "messages")) {
            for (String model : List.of(
                    "test-model", "model-responses", "model-anthropic")) {
                String path = switch (inbound) {
                    case "chat" -> "/v1/chat/completions";
                    case "responses" -> "/v1/responses";
                    default -> "/v1/messages";
                };
                String body = switch (inbound) {
                    case "chat" -> """
                            {"model":"%s","messages":[{"role":"user","content":"hi"}]}
                            """.formatted(model);
                    case "responses" -> """
                            {"model":"%s","input":"hi"}
                            """.formatted(model);
                    default -> """
                            {"model":"%s","max_tokens":16,
                             "messages":[{"role":"user","content":"hi"}]}
                            """.formatted(model);
                };
                client.post().uri(path)
                        .header("Authorization", "Bearer " + apiKey)
                        .contentType(MediaType.APPLICATION_JSON)
                        .bodyValue(body)
                        .exchange()
                        .expectStatus().isOk()
                        .expectBody(String.class)
                        .value(response -> assertThat(response).contains("hello"));
            }
        }
    }

    @Test
    void rejectsMissingApiKey() {
        client.post().uri("/v1/chat/completions")
                .contentType(MediaType.APPLICATION_JSON)
                .bodyValue("""
                        {"model":"test-model","messages":[{"role":"user","content":"hi"}]}
                        """)
                .exchange()
                .expectStatus().isUnauthorized()
                .expectBody(JsonNode.class)
                .value(body -> assertThat(body.get("error")).isNotNull());
    }

    @Test
    void acceptsRequestBodyLargerThan256KbWithinConfigured2MbLimit() {
        String largePrompt = "a".repeat(350_000);
        String payload = """
                {"model":"test-model","messages":[{"role":"user","content":"%s"}]}
                """.formatted(largePrompt);

        client.post()
                .uri("/v1/chat/completions")
                .header(HttpHeaderNames.AUTHORIZATION.toString(), "Bearer " + apiKey)
                .contentType(MediaType.APPLICATION_JSON)
                .bodyValue(payload)
                .exchange()
                .expectStatus().isOk()
                .expectBody(JsonNode.class)
                .value(body -> assertThat(body.get("choices").get(0)
                        .get("message").get("content").asString()).isEqualTo("hello"));
    }

    @Test
    void returns413WhenRequestBodyExceedsConfigured2MbLimit() {
        String oversizedPrompt = "a".repeat(2_200_000);
        String payload = """
                {"model":"test-model","messages":[{"role":"user","content":"%s"}]}
                """.formatted(oversizedPrompt);

        client.post()
                .uri("/v1/messages")
                .header("x-api-key", apiKey)
                .header("anthropic-version", "2023-06-01")
                .contentType(MediaType.APPLICATION_JSON)
                .bodyValue(payload)
                .exchange()
                .expectStatus().isEqualTo(413)
                .expectBody(JsonNode.class)
                .value(body -> assertThat(body.get("error").get("type").asString())
                        .isEqualTo("invalid_request_error"));
    }

    @Test
    void largeWalletBalanceAbove1e14RemainsExactIntegerAcrossReserveAndSettle() {
        String walletKey = RedisKeys.of("local").walletAvailable(wallet.workspaceId());
        long initialUnits = 10_000_000_000_000_000L; // $100,000,000 (above Lua 1e14 & 2^53)
        redis.opsForValue().set(walletKey, Long.toString(initialUnits), Duration.ofHours(1)).block();

        for (int i = 0; i < 4; i++) {
            client.post()
                    .uri("/v1/chat/completions")
                    .header(HttpHeaderNames.AUTHORIZATION.toString(), "Bearer " + apiKey)
                    .contentType(MediaType.APPLICATION_JSON)
                    .bodyValue("""
                            {"model":"test-model","stream":true,"messages":[{"role":"user","content":"hi"}]}
                            """)
                    .exchange()
                    .expectStatus().isOk()
                    .expectBody(String.class)
                    .value(body -> assertThat(body).contains("[DONE]"));

            String current = redis.opsForValue().get(walletKey).block();
            assertThat(current).isNotNull().matches("^-?[0-9]+$");
        }

        long finalUnits = Long.parseLong(redis.opsForValue().get(walletKey).block());
        assertThat(finalUnits).isLessThan(initialUnits);
        assertThat(billingEvents.eventsFor(wallet.id())).hasSize(4);
    }

    private List<RequestLogEvent> awaitRequestLogs(UUID workspaceId) {
        long deadline = System.nanoTime() + Duration.ofSeconds(3).toNanos();
        while (System.nanoTime() < deadline) {
            List<RequestLogEvent> found = requestLogs.eventsFor(workspaceId);
            if (!found.isEmpty()) {
                return found;
            }
            try {
                Thread.sleep(10);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                break;
            }
        }
        return requestLogs.eventsFor(workspaceId);
    }

    private static PriceVersion price(UUID downstreamId, Instant now, CurrencyCode usd) {
        return new PriceVersion(
                PRICE_ID, PriceScope.DOWNSTREAM, downstreamId, null, usd,
                Money.of("1", "USD"), Money.of("2", "USD"),
                Money.of("0.1", "USD"), Money.of("0.2", "USD"),
                now, now);
    }

    @TestConfiguration
    static class SnapshotFixture {

        @Bean
        @Primary
        SnapshotSource snapshotSource() {
            UUID providerId = UUID.randomUUID();
            UUID chatModelId = UUID.randomUUID();
            UUID responsesModelId = UUID.randomUUID();
            UUID anthropicModelId = UUID.randomUUID();
            UUID chatRouteId = UUID.randomUUID();
            UUID responsesRouteId = UUID.randomUUID();
            UUID anthropicRouteId = UUID.randomUUID();
            UUID groupId = GROUP_ID;
            Instant now = Instant.now();
            CurrencyCode usd = CurrencyCode.of("USD");
            PriceVersion chatPrice = price(DOWNSTREAM_ID, now, usd);
            PriceVersion responsesPrice = price(RESPONSES_DOWNSTREAM_ID, now, usd);
            PriceVersion anthropicPrice = price(ANTHROPIC_DOWNSTREAM_ID, now, usd);
            GatewaySnapshot snapshot = new GatewaySnapshot(
                    List.of(new GatewaySnapshot.ProviderView(
                            providerId, "mock",
                            URI.create("http://127.0.0.1:" + UPSTREAM.port() + "/v1"),
                            null, CatalogStatus.ACTIVE)),
                    List.of(
                            new GatewaySnapshot.ProviderModelView(
                                    chatModelId, providerId, "upstream-model",
                                    UpstreamProtocol.OPENAI_CHAT,
                                    ModelCapabilities.empty(), CatalogStatus.ACTIVE),
                            new GatewaySnapshot.ProviderModelView(
                                    responsesModelId, providerId, "upstream-model",
                                    UpstreamProtocol.OPENAI_RESPONSES,
                                    ModelCapabilities.empty(), CatalogStatus.ACTIVE),
                            new GatewaySnapshot.ProviderModelView(
                                    anthropicModelId, providerId, "upstream-model",
                                    UpstreamProtocol.ANTHROPIC_MESSAGES,
                                    ModelCapabilities.empty(), CatalogStatus.ACTIVE)),
                    List.of(new GatewaySnapshot.ModelGroupView(
                            groupId, "smart", RoutingStrategy.PRIORITY_WEIGHTED,
                            CatalogStatus.ACTIVE)),
                    List.of(
                            new GatewaySnapshot.DownstreamModelView(
                                    DOWNSTREAM_ID, groupId, "test-model", "Test Model",
                                    ModelCapabilities.empty(), CatalogStatus.ACTIVE, chatPrice),
                            new GatewaySnapshot.DownstreamModelView(
                                    RESPONSES_DOWNSTREAM_ID, groupId, "model-responses", "Responses",
                                    ModelCapabilities.empty(), CatalogStatus.ACTIVE, responsesPrice),
                            new GatewaySnapshot.DownstreamModelView(
                                    ANTHROPIC_DOWNSTREAM_ID, groupId, "model-anthropic", "Anthropic",
                                    ModelCapabilities.empty(), CatalogStatus.ACTIVE, anthropicPrice)),
                    List.of(
                            new GatewaySnapshot.RouteView(
                                    chatRouteId, DOWNSTREAM_ID, chatModelId, 0, 100, null,
                                    CatalogStatus.ACTIVE),
                            new GatewaySnapshot.RouteView(
                                    responsesRouteId, RESPONSES_DOWNSTREAM_ID, responsesModelId,
                                    0, 100, null, CatalogStatus.ACTIVE),
                            new GatewaySnapshot.RouteView(
                                    anthropicRouteId, ANTHROPIC_DOWNSTREAM_ID, anthropicModelId,
                                    0, 100, null, CatalogStatus.ACTIVE)));
            return () -> snapshot;
        }
        @Bean
        @Primary
        CapturingBillingEventPublisher capturingBillingEventPublisher() {
            return new CapturingBillingEventPublisher();
        }

        @Bean
        @Primary
        CapturingRequestLogPublisher capturingRequestLogPublisher() {
            return new CapturingRequestLogPublisher();
        }

        @Bean
        @Primary
        CapturingRequestArchiver capturingRequestArchiver(tools.jackson.databind.ObjectMapper mapper) {
            return new CapturingRequestArchiver(mapper);
        }
    }

    static class CapturingRequestArchiver
            implements RequestArchiver, org.springframework.beans.factory.DisposableBean {

        private final tools.jackson.databind.ObjectMapper mapper;
        private final java.util.Map<String, byte[]> objects =
                new java.util.concurrent.ConcurrentHashMap<>();
        private final ArchiveStore store = new ArchiveStore() {
            @Override
            public void ensureBucketAndLifecycle(String bucket) {
            }

            @Override
            public void uploadSegment(String bucket, String key, java.nio.file.Path segmentFile) {
                try {
                    objects.put(key, java.nio.file.Files.readAllBytes(segmentFile));
                } catch (java.io.IOException e) {
                    throw new RuntimeException(e);
                }
            }

            @Override
            public byte[] downloadRange(String bucket, String key, long offset, int length) {
                byte[] data = objects.get(key);
                if (data == null) {
                    throw new IllegalStateException("missing object: " + key);
                }
                return java.util.Arrays.copyOfRange(data, (int) offset, (int) offset + length);
            }
        };
        private final java.util.EnumMap<RetentionTier, SegmentArchiveBundler> bundlers =
                new java.util.EnumMap<>(RetentionTier.class);

        CapturingRequestArchiver(tools.jackson.databind.ObjectMapper mapper) {
            this.mapper = mapper;
            try {
                java.nio.file.Path dir = java.nio.file.Files.createTempDirectory("hyperllm-gw-archive-");
                for (RetentionTier tier : RetentionTier.values()) {
                    bundlers.put(tier, new SegmentArchiveBundler(
                            "test-archive",
                            tier,
                            "gw-test",
                            dir,
                            1024 * 1024,
                            Duration.ofSeconds(60),
                            store,
                            mapper));
                }
            } catch (java.io.IOException e) {
                throw new RuntimeException(e);
            }
        }

        private final java.util.concurrent.atomic.AtomicReference<String> lastThread =
                new java.util.concurrent.atomic.AtomicReference<>();

        @Override
        public java.util.concurrent.CompletableFuture<ArchivePointer> archiveRequestBody(
                RetentionTier tier,
                byte[] rawUtf8Body
        ) {
            return bundlers.get(tier).appendAsync(rawUtf8Body);
        }

        @Override
        public java.util.concurrent.CompletableFuture<ArchivePointer> archiveMetadata(
                RequestArchivePayload metadataPayload
        ) {
            lastThread.set(Thread.currentThread().getName());
            RetentionTier tier = RetentionTier.fromWire(metadataPayload.retentionTier());
            return bundlers.get(tier).appendAsync(mapper.writeValueAsBytes(metadataPayload));
        }

        @Override
        public ArchivePointer archive(RequestArchivePayload payload) {
            lastThread.set(Thread.currentThread().getName());
            RetentionTier tier = RetentionTier.fromWire(payload.retentionTier());
            return bundlers.get(tier).append(payload);
        }

        String lastThreadName() {
            return lastThread.get();
        }

        RequestArchivePayload read(ArchivePointer requestPointer, ArchivePointer metadataPointer) {
            bundlers.values().forEach(SegmentArchiveBundler::flushSync);
            return store.readPayload(requestPointer, metadataPointer, mapper);
        }

        @Override
        public void destroy() {
            bundlers.values().forEach(SegmentArchiveBundler::close);
        }
    }

    static class CapturingRequestLogPublisher implements RequestLogPublisher {

        private final java.util.concurrent.CopyOnWriteArrayList<RequestLogEvent> events =
                new java.util.concurrent.CopyOnWriteArrayList<>();
        private final java.util.concurrent.atomic.AtomicReference<String> lastThread =
                new java.util.concurrent.atomic.AtomicReference<>();

        @Override
        public void publish(RequestLogEvent event) {
            lastThread.set(Thread.currentThread().getName());
            events.add(event);
        }

        String lastThreadName() {
            return lastThread.get();
        }

        List<RequestLogEvent> eventsFor(UUID workspaceId) {
            return events.stream()
                    .filter(event -> event.workspaceId().equals(workspaceId))
                    .toList();
        }

        void clear() {
            events.clear();
        }
    }

    static class CapturingBillingEventPublisher implements BillingEventPublisher {

        private final java.util.concurrent.CopyOnWriteArrayList<BillingSettlementEvent> events =
                new java.util.concurrent.CopyOnWriteArrayList<>();

        @Override
        public void publish(BillingSettlementEvent event) {
            events.add(event);
        }

        @Override
        public boolean isBackpressured() {
            return false;
        }

        List<BillingSettlementEvent> eventsFor(UUID walletId) {
            return events.stream()
                    .filter(event -> event.walletId().equals(walletId))
                    .toList();
        }

        void clear() {
            events.clear();
        }
    }
}
