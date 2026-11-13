package app.maltese.hyperllm.admin;

import app.maltese.hyperllm.admin.security.AdminPrincipal;
import app.maltese.hyperllm.admin.web.RequestIdFilter;
import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.ArchiveStore;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;
import app.maltese.hyperllm.common.archive.RetentionTier;
import app.maltese.hyperllm.common.archive.SegmentArchiveBundler;
import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.domain.account.AdminAccountRepository;
import app.maltese.hyperllm.domain.account.NewAdminAccount;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import com.jayway.jsonpath.JsonPath;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.Primary;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.MediaType;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.context.WebApplicationContext;
import org.testcontainers.containers.GenericContainer;
import org.testcontainers.containers.wait.strategy.Wait;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;
import tools.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.math.BigDecimal;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Duration;
import java.time.Instant;
import java.util.Arrays;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;

import static org.hamcrest.Matchers.hasItem;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.patch;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

@SpringBootTest(classes = AdminApplication.class)
@Import(AdminApiTest.ArchiveFixture.class)
@ActiveProfiles("local")
@Testcontainers
class AdminApiTest {

    private static final byte[] CREDENTIAL_KEY = new byte[32];

    static {
        java.util.Arrays.fill(CREDENTIAL_KEY, (byte) 9);
    }

    @Container
    static final PostgreSQLContainer POSTGRES = new PostgreSQLContainer("postgres:18");

    @Container
    static final GenericContainer<?> REDIS = new GenericContainer<>("redis").withExposedPorts(6379);

    @Container
    static final GenericContainer<?> CLICKHOUSE = new GenericContainer<>("clickhouse/clickhouse-server:25.8")
            .withEnv("CLICKHOUSE_DB", "hyperllm")
            .withEnv("CLICKHOUSE_USER", "hyperllm")
            .withEnv("CLICKHOUSE_PASSWORD", "hyperllm")
            .withEnv("CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT", "1")
            .withExposedPorts(8123)
            .waitingFor(Wait.forHttp("/ping").forStatusCode(200));

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("spring.datasource.url", POSTGRES::getJdbcUrl);
        registry.add("spring.datasource.username", POSTGRES::getUsername);
        registry.add("spring.datasource.password", POSTGRES::getPassword);
        registry.add("spring.data.redis.host", REDIS::getHost);
        registry.add("spring.data.redis.port", () -> REDIS.getMappedPort(6379));
        registry.add("hyperllm.clickhouse.url",
                () -> "http://" + CLICKHOUSE.getHost() + ":" + CLICKHOUSE.getMappedPort(8123));
        registry.add("hyperllm.credentials.key",
                () -> Base64.getEncoder().encodeToString(CREDENTIAL_KEY));
    }

    @Autowired
    private WebApplicationContext webContext;

    @Autowired
    private AdminAccountRepository adminAccounts;
    @Autowired
    private WalletRepository wallets;
    @Autowired
    private StringRedisTemplate redis;
    @Autowired
    private ClickHouseRequestLogStore requestLogs;
    @Autowired
    private InMemoryArchiveStore archiveStore;
    @Autowired
    private ObjectMapper objectMapper;

    private MockMvc mvc;
    private UUID adminId;

    @BeforeEach
    void setUp() {
        mvc = MockMvcBuilders.webAppContextSetup(webContext)
                .addFilters(new RequestIdFilter())
                .build();
        adminId = adminAccounts.insert(new NewAdminAccount(
                "admin-" + UUID.randomUUID() + "@example.com",
                "Admin",
                "admin")).id();
    }

    @Test
    void createsUserWorkspaceProjectAndWritesAudit() throws Exception {
        String userId = createUser("user-" + UUID.randomUUID() + "@example.com");
        String workspaceId = createWorkspace(userId, "acme-" + UUID.randomUUID());
        String projectId = createProject(workspaceId, "project-" + UUID.randomUUID());

        mvc.perform(get("/v1/admin/projects/{id}", projectId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.code").value("ok"))
                .andExpect(jsonPath("$.data.id").value(projectId));

        mvc.perform(get("/v1/admin/audit-logs")
                        .param("workspace_id", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.items[*].objectType", hasItem("workspace")))
                .andExpect(jsonPath("$.data.items[*].objectType", hasItem("workspace_member")))
                .andExpect(jsonPath("$.data.items[*].objectType", hasItem("project")));
    }

    @Test
    void listsWorkspacesForUser() throws Exception {
        String userId = createUser("user-" + UUID.randomUUID() + "@example.com");
        String workspaceId = createWorkspace(userId, "workspace-" + UUID.randomUUID());

        mvc.perform(get("/v1/admin/workspaces/by-user/{userId}", userId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[*].id", hasItem(workspaceId)));
    }

    @Test
    void rejectsDuplicateEmail() throws Exception {
        String email = "duplicate-" + UUID.randomUUID() + "@example.com";
        createUser(email);

        mvc.perform(post("/v1/admin/users")
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"%s","displayName":"Duplicate"}
                                """.formatted(email)))
                .andExpect(status().isConflict())
                .andExpect(jsonPath("$.code").value("conflict"))
                .andExpect(jsonPath("$.requestId").isNotEmpty());
    }

    @Test
    void requiresAdminHeader() throws Exception {
        mvc.perform(get("/v1/admin/users"))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.code").value("unauthenticated"));
    }

    @Test
    void returnsValidationProblem() throws Exception {
        mvc.perform(post("/v1/admin/users")
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"not-an-email"}
                                """))
                .andExpect(status().isBadRequest())
                .andExpect(jsonPath("$.code").value("validation_failed"))
                .andExpect(jsonPath("$.errors[0].field").value("email"));
    }

    @Test
    void encryptsProviderCredentialAndNeverReturnsIt() throws Exception {
        MvcResult result = mvc.perform(post("/v1/admin/providers")
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"name":"openai","baseUrl":"https://api.openai.com",
                                 "credential":"provider-secret"}
                                """))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.hasCredential").value(true))
                .andExpect(header().exists("X-Request-Id"))
                .andReturn();

        String body = result.getResponse().getContentAsString();
        org.assertj.core.api.Assertions.assertThat(body).doesNotContain("provider-secret");

        String providerId = JsonPath.read(body, "$.data.id");
        mvc.perform(get("/v1/admin/providers/{id}", providerId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.hasCredential").value(true));
    }

    @Test
    void adjustsWalletBalanceInPostgresAndRealtimeRedisWithoutOverwritingInFlightDelta() throws Exception {
        String userId = createUser("adjust-" + UUID.randomUUID() + "@example.com");
        String workspaceId = createWorkspace(userId, "adjust-" + UUID.randomUUID());
        mvc.perform(post("/v1/admin/workspaces/{id}/wallet", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"currency":"USD"}
                                """))
                .andExpect(status().isCreated());

        // Simulate in-flight realtime balance in Redis (e.g. -2.00 already spent by gateway, not yet flushed to PG).
        String redisKey = RedisKeys.of("local").walletAvailable(UUID.fromString(workspaceId));
        redis.opsForValue().set(redisKey, "-200000000", Duration.ofHours(24));

        mvc.perform(post("/v1/admin/workspaces/{id}/wallet/adjustments", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"direction":"credit","amount":"12.50"}
                                """))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.balance").value("10.50000000"))
                .andExpect(jsonPath("$.data.version").value(1));

        var wallet = wallets.findByWorkspaceId(UUID.fromString(workspaceId)).orElseThrow();
        org.assertj.core.api.Assertions.assertThat(wallet.balance())
                .isEqualByComparingTo("12.50000000");
        org.assertj.core.api.Assertions.assertThat(wallet.version()).isEqualTo(1L);
        org.assertj.core.api.Assertions.assertThat(redis.opsForValue().get(redisKey))
                .isEqualTo("1050000000");
    }

    @Test
    void createsWalletWithZeroBalance() throws Exception {
        String userId = createUser("wallet-" + UUID.randomUUID() + "@example.com");
        String workspaceId = createWorkspace(userId, "wallet-" + UUID.randomUUID());

        mvc.perform(post("/v1/admin/workspaces/{id}/wallet", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"currency":"USD"}
                                """))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.currency").value("USD"));

        mvc.perform(get("/v1/admin/workspaces/{id}/wallet", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.balance").value("0.00000000"));
    }

    @Test
    void queriesWorkspaceRequestLogsFromClickHouse() throws Exception {
        requestLogs.ensureSchema();
        String userId = createUser("logs-" + UUID.randomUUID() + "@example.com");
        String workspaceId = createWorkspace(userId, "logs-" + UUID.randomUUID());
        UUID wsUuid = UUID.fromString(workspaceId);
        UUID reqId = UUID.randomUUID();
        requestLogs.insertBatch(List.of(new RequestLogEvent(
                reqId,
                Instant.parse("2026-03-10T08:15:00.250Z"),
                wsUuid, null, null, null,
                "anthropic_messages", "openai_chat", "claude-sonnet",
                null, "gpt-5", true, 200, RequestLogEvent.OUTCOME_SUCCESS, null,
                35, 920, 500, 120, 0, 0, "upstream", new BigDecimal("0.00230000"), "USD")));

        mvc.perform(get("/v1/admin/workspaces/{id}/request-logs", workspaceId)
                        .param("from", "2026-03-01T00:00:00Z")
                        .param("to", "2026-03-31T23:59:59Z")
                        .param("model", "claude-sonnet")
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.items.length()").value(1))
                .andExpect(jsonPath("$.data.items[0].requestId").value(reqId.toString()))
                .andExpect(jsonPath("$.data.items[0].ttftMs").value(35))
                .andExpect(jsonPath("$.data.items[0].amount").value("0.00230000"))
                .andExpect(jsonPath("$.data.hasMore").value(false));

        mvc.perform(get("/v1/admin/workspaces/{id}/request-logs", workspaceId)
                        .param("from", "not-a-timestamp")
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isBadRequest())
                .andExpect(jsonPath("$.code").value("validation_failed"));
    }

    @Test
    void togglesWorkspaceZdrFlag() throws Exception {
        String userId = createUser("zdr-" + UUID.randomUUID() + "@example.com");
        MvcResult created = mvc.perform(post("/v1/admin/workspaces")
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"name":"ZDR Org","slug":"zdr-%s","ownerUserId":"%s","zdrEnabled":true}
                                """.formatted(UUID.randomUUID().toString().substring(0, 8), userId)))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.zdrEnabled").value(true))
                .andReturn();
        String workspaceId = JsonPath.read(created.getResponse().getContentAsString(), "$.data.id");

        mvc.perform(patch("/v1/admin/workspaces/{id}", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"zdrEnabled":false}
                                """))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.zdrEnabled").value(false));
    }

    @Test
    void downloadsArchivedRequestPayloadAndWritesAuditLog() throws Exception {
        requestLogs.ensureSchema();
        String userId = createUser("archive-" + UUID.randomUUID() + "@example.com");
        String workspaceId = createWorkspace(userId, "archive-" + UUID.randomUUID());
        UUID wsUuid = UUID.fromString(workspaceId);
        UUID reqId = UUID.randomUUID();
        UUID unarchivedId = UUID.randomUUID();
        Instant occurredAt = Instant.parse("2026-04-02T12:00:00.000Z");

        RequestArchivePayload payload = new RequestArchivePayload(
                reqId,
                occurredAt,
                wsUuid,
                null,
                null,
                "claude-sonnet",
                "anthropic_messages",
                "openai_chat",
                true,
                true,
                false,
                RetentionTier.ZDR.wireValue(),
                200,
                RequestLogEvent.OUTCOME_SUCCESS,
                null,
                "{\"model\":\"claude-sonnet\",\"messages\":[{\"role\":\"user\",\"content\":\"sensitive prompt\"}]}",
                new RequestArchivePayload.ArchivedResponse(
                        "reconstructed assistant reply",
                        "chain of thought",
                        List.of(new RequestArchivePayload.ToolCall("tc_1", "get_weather", "{\"city\":\"NYC\"}")),
                        "stop",
                        null,
                        null));

        Path tempSpool = Files.createTempDirectory("admin-archive-test-");
        ArchivePointer reqPointer;
        ArchivePointer metaPointer;
        try (SegmentArchiveBundler bundler = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.ZDR,
                "gw-test",
                tempSpool,
                1024 * 1024,
                Duration.ofSeconds(60),
                archiveStore,
                objectMapper)) {
            reqPointer = bundler.appendAsync(
                    payload.requestBody().getBytes(java.nio.charset.StandardCharsets.UTF_8)).get();
            metaPointer = bundler.appendAsync(
                    objectMapper.writeValueAsBytes(payload.withRequestBody(null))).get();
            bundler.flushSync();
        }

        requestLogs.insertBatch(List.of(
                new RequestLogEvent(
                        reqId, occurredAt, wsUuid, null, null, null,
                        "anthropic_messages", "openai_chat", "claude-sonnet",
                        null, "gpt-5", true, 200, RequestLogEvent.OUTCOME_SUCCESS, null,
                        25, 420, 100, 50, 0, 0, "upstream", new BigDecimal("0.00100000"), "USD",
                        true, false, RetentionTier.ZDR.wireValue(),
                        metaPointer.bucket(), metaPointer.key(), metaPointer.offset(), metaPointer.length(),
                        metaPointer.recordOffset(), metaPointer.recordLength(),
                        reqPointer.key(), reqPointer.offset(), reqPointer.length(),
                        reqPointer.recordOffset(), reqPointer.recordLength()),
                new RequestLogEvent(
                        unarchivedId, occurredAt.minusSeconds(10), wsUuid, null, null, null,
                        "openai_chat", "openai_chat", "gpt-5",
                        null, "gpt-5", false, 200, RequestLogEvent.OUTCOME_SUCCESS, null,
                        10, 100, 10, 5, 0, 0, "upstream", new BigDecimal("0.00010000"), "USD")));

        mvc.perform(get("/v1/admin/workspaces/{id}/request-logs", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.items[0].requestId").value(reqId.toString()))
                .andExpect(jsonPath("$.data.items[0].zdr").value(true))
                .andExpect(jsonPath("$.data.items[0].retentionTier").value("zdr"))
                .andExpect(jsonPath("$.data.items[0].hasArchive").value(true))
                .andExpect(jsonPath("$.data.items[1].hasArchive").value(false));

        mvc.perform(get("/v1/admin/workspaces/{id}/request-logs/{reqId}/payload", workspaceId, reqId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.requestId").value(reqId.toString()))
                .andExpect(jsonPath("$.data.zdr").value(true))
                .andExpect(jsonPath("$.data.retentionTier").value("zdr"))
                .andExpect(jsonPath("$.data.requestBody").value(payload.requestBody()))
                .andExpect(jsonPath("$.data.response.text").value("reconstructed assistant reply"))
                .andExpect(jsonPath("$.data.response.thinking").value("chain of thought"))
                .andExpect(jsonPath("$.data.response.toolCalls[0].name").value("get_weather"));

        mvc.perform(get("/v1/admin/workspaces/{id}/request-logs/{reqId}/payload", workspaceId, unarchivedId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isNotFound())
                .andExpect(jsonPath("$.code").value("not_found"));

        mvc.perform(get("/v1/admin/audit-logs")
                        .param("workspace_id", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.items[*].action", hasItem("view_payload")))
                .andExpect(jsonPath("$.data.items[*].objectType", hasItem("request_log")));
    }

    @TestConfiguration
    static class ArchiveFixture {

        @Bean
        @Primary
        InMemoryArchiveStore inMemoryArchiveStore() {
            return new InMemoryArchiveStore();
        }
    }

    static class InMemoryArchiveStore implements ArchiveStore {

        private final Map<String, byte[]> objects = new ConcurrentHashMap<>();

        @Override
        public void ensureBucketAndLifecycle(String bucket) {
        }

        @Override
        public void uploadSegment(String bucket, String key, Path segmentFile) {
            try {
                objects.put(key, Files.readAllBytes(segmentFile));
            } catch (IOException e) {
                throw new RuntimeException(e);
            }
        }

        @Override
        public byte[] downloadRange(String bucket, String key, long offset, int length) {
            byte[] data = objects.get(key);
            if (data == null) {
                throw new NoSuchElementException("missing key: " + key);
            }
            return Arrays.copyOfRange(data, (int) offset, (int) offset + length);
        }
    }

    private String createUser(String email) throws Exception {
        MvcResult result = mvc.perform(post("/v1/admin/users")
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"%s","displayName":"User"}
                                """.formatted(email)))
                .andExpect(status().isCreated())
                .andReturn();
        return JsonPath.read(result.getResponse().getContentAsString(), "$.data.id");
    }

    private String createWorkspace(String ownerId, String slug) throws Exception {
        MvcResult result = mvc.perform(post("/v1/admin/workspaces")
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"name":"Acme","slug":"%s","ownerUserId":"%s"}
                                """.formatted(slug, ownerId)))
                .andExpect(status().isCreated())
                .andReturn();
        return JsonPath.read(result.getResponse().getContentAsString(), "$.data.id");
    }

    private String createProject(String workspaceId, String slug) throws Exception {
        MvcResult result = mvc.perform(post("/v1/admin/workspaces/{id}/projects", workspaceId)
                        .header(AdminPrincipal.HEADER, adminId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"name":"Default","slug":"%s"}
                                """.formatted(slug)))
                .andExpect(status().isCreated())
                .andReturn();
        return JsonPath.read(result.getResponse().getContentAsString(), "$.data.id");
    }
}
