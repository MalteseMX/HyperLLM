package app.maltese.hyperllm.console;

import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import app.maltese.hyperllm.common.crypto.ApiKeyGenerator;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.common.redis.RedisKeys;
import app.maltese.hyperllm.console.web.RequestIdFilter;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.domain.account.NewUserAccount;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import app.maltese.hyperllm.domain.apikey.ApiKey;
import app.maltese.hyperllm.domain.apikey.ApiKeyRepository;
import app.maltese.hyperllm.domain.apikey.ApiKeyStatus;
import app.maltese.hyperllm.domain.audit.AuditLog;
import app.maltese.hyperllm.domain.audit.AuditLogRepository;
import app.maltese.hyperllm.domain.billing.NewWallet;
import app.maltese.hyperllm.domain.billing.WalletRepository;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.tenancy.NewProject;
import app.maltese.hyperllm.domain.tenancy.NewWorkspace;
import app.maltese.hyperllm.domain.tenancy.NewWorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.Project;
import app.maltese.hyperllm.domain.tenancy.ProjectRepository;
import app.maltese.hyperllm.domain.tenancy.Workspace;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRepository;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRole;
import com.jayway.jsonpath.JsonPath;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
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

import java.math.BigDecimal;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.hamcrest.Matchers.hasItem;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

@SpringBootTest(classes = ConsoleApplication.class)
@ActiveProfiles("local")
@Testcontainers
class ConsoleApiTest {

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
    }

    @Autowired
    private WebApplicationContext webContext;
    @Autowired
    private UserAccountRepository users;
    @Autowired
    private WorkspaceRepository workspaces;
    @Autowired
    private ProjectRepository projects;
    @Autowired
    private ApiKeyRepository apiKeys;
    @Autowired
    private WalletRepository wallets;
    @Autowired
    private AuditLogRepository auditLogs;
    @Autowired
    private StringRedisTemplate redis;
    @Autowired
    private ClickHouseRequestLogStore requestLogs;

    private MockMvc mvc;
    private UserAccount owner;
    private Workspace workspace;
    private Project project;

    @BeforeEach
    void setUp() {
        mvc = MockMvcBuilders.webAppContextSetup(webContext)
                .addFilters(new RequestIdFilter())
                .build();
        owner = users.insert(new NewUserAccount(
                "owner-" + UUID.randomUUID() + "@example.com", "Owner"));
        workspace = workspaces.insert(
                new NewWorkspace("Acme", "acme-" + UUID.randomUUID()));
        workspaces.addMember(new NewWorkspaceMember(
                workspace.id(), owner.id(), WorkspaceRole.OWNER));
        project = projects.insert(new NewProject(
                workspace.id(), "Default", "project-" + UUID.randomUUID()));
        wallets.insert(new NewWallet(workspace.id(), CurrencyCode.of("USD")));
    }

    @Test
    void listsWorkspaceAndCreatesProjectAndApiKey() throws Exception {
        mvc.perform(get("/v1/console/workspaces")
                        .header(UserPrincipal.HEADER, owner.id()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[0].id").value(workspace.id().toString()));

        MvcResult projectResult = mvc.perform(post("/v1/console/workspaces/{id}/projects", workspace.id())
                        .header(UserPrincipal.HEADER, owner.id())
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"name":"Second","slug":"second-%s"}
                                """.formatted(UUID.randomUUID())))
                .andExpect(status().isCreated())
                .andReturn();
        String secondProjectId = JsonPath.read(
                projectResult.getResponse().getContentAsString(), "$.data.id");

        MvcResult keyResult = mvc.perform(post("/v1/console/projects/{id}/api-keys", secondProjectId)
                        .header(UserPrincipal.HEADER, owner.id())
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"name":"default"}
                                """))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.key.keyPrefix").isNotEmpty())
                .andReturn();

        String body = keyResult.getResponse().getContentAsString();
        String plaintext = JsonPath.read(body, "$.data.plaintext");
        String keyId = JsonPath.read(body, "$.data.key.id");
        assertThat(plaintext).matches("^sk-[a-z0-9]{48}$");
        assertThat(plaintext).hasSize(51);
        assertThat(plaintext.substring(0, 12))
                .isEqualTo(JsonPath.read(body, "$.data.key.keyPrefix"));

        ApiKey stored = apiKeys.findByKeyHash(ApiKeyGenerator.hash(plaintext)).orElseThrow();
        assertThat(stored.id().toString()).isEqualTo(keyId);

        mvc.perform(get("/v1/console/projects/{id}/api-keys", secondProjectId)
                        .header(UserPrincipal.HEADER, owner.id()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[0].keyPrefix").value(plaintext.substring(0, 12)));

        mvc.perform(post("/v1/console/api-keys/{id}/revoke", keyId)
                        .header(UserPrincipal.HEADER, owner.id()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.status").value("revoked"));

        assertThat(apiKeys.findById(UUID.fromString(keyId)).orElseThrow().status())
                .isEqualTo(ApiKeyStatus.REVOKED);
    }

    @Test
    void addsMembersByEmailAndUserIdAndReturnsTheirIdentity() throws Exception {
        UserAccount byEmail = users.insert(new NewUserAccount(
                "member-" + UUID.randomUUID() + "@example.com", "Email Member"));
        UserAccount byId = users.insert(new NewUserAccount(
                "member-" + UUID.randomUUID() + "@example.com", "ID Member"));

        mvc.perform(post("/v1/console/workspaces/{id}/members", workspace.id())
                        .header(UserPrincipal.HEADER, owner.id())
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"%s","role":"member"}
                                """.formatted(byEmail.email().toUpperCase(java.util.Locale.ROOT))))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.userId").value(byEmail.id().toString()))
                .andExpect(jsonPath("$.data.email").value(byEmail.email()))
                .andExpect(jsonPath("$.data.displayName").value("Email Member"));

        mvc.perform(post("/v1/console/workspaces/{id}/members", workspace.id())
                        .header(UserPrincipal.HEADER, owner.id())
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"userId":"%s","role":"member"}
                                """.formatted(byId.id())))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.userId").value(byId.id().toString()));

        mvc.perform(get("/v1/console/workspaces/{id}/members", workspace.id())
                        .header(UserPrincipal.HEADER, owner.id()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[?(@.userId == '%s')].email".formatted(byEmail.id()), hasItem(byEmail.email())));
    }

    @Test
    void rejectsNonMemberAndMissingHeader() throws Exception {
        UserAccount outsider = users.insert(new NewUserAccount(
                "outsider-" + UUID.randomUUID() + "@example.com", "Outsider"));

        mvc.perform(get("/v1/console/workspaces/{id}", workspace.id())
                        .header(UserPrincipal.HEADER, outsider.id()))
                .andExpect(status().isForbidden())
                .andExpect(jsonPath("$.code").value("forbidden"));

        mvc.perform(get("/v1/console/workspaces"))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.code").value("unauthenticated"));
    }

    @Test
    void readsWalletAndAuditTrail() throws Exception {
        mvc.perform(get("/v1/console/workspaces/{id}/wallet", workspace.id())
                        .header(UserPrincipal.HEADER, owner.id()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.balance").value("0.00000000"));

        redis.opsForValue().set(
                RedisKeys.of("local").walletAvailable(workspace.id()),
                "4250000000",
                Duration.ofHours(24));
        mvc.perform(get("/v1/console/workspaces/{id}/wallet", workspace.id())
                        .header(UserPrincipal.HEADER, owner.id()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.balance").value("42.50000000"));

        mvc.perform(post("/v1/console/workspaces")
                        .header(UserPrincipal.HEADER, owner.id())
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"name":"Audited","slug":"audited-%s"}
                                """.formatted(UUID.randomUUID())))
                .andExpect(status().isCreated());

        var logs = auditLogs.listByUser(owner.id(), 10, 0);
        assertThat(logs)
                .extracting(AuditLog::objectType)
                .contains("workspace");
    }

    @Test
    void queriesWorkspaceRequestLogsAndEnforcesMembership() throws Exception {
        requestLogs.ensureSchema();
        UUID reqId = UUID.randomUUID();
        requestLogs.insertBatch(List.of(new RequestLogEvent(
                reqId,
                Instant.parse("2026-04-05T10:00:00.000Z"),
                workspace.id(), project.id(), null, null,
                "openai_chat", "openai_chat", "gpt-5",
                null, "gpt-5", false, 200, RequestLogEvent.OUTCOME_SUCCESS, null,
                80, 180, 200, 50, 0, 0, "upstream", new BigDecimal("0.00090000"), "USD")));

        mvc.perform(get("/v1/console/workspaces/{id}/request-logs", workspace.id())
                        .param("from", "2026-04-01T00:00:00Z")
                        .param("to", "2026-04-30T23:59:59Z")
                        .param("project_id", project.id().toString())
                        .header(UserPrincipal.HEADER, owner.id()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.items.length()").value(1))
                .andExpect(jsonPath("$.data.items[0].requestId").value(reqId.toString()))
                .andExpect(jsonPath("$.data.items[0].durationMs").value(180))
                .andExpect(jsonPath("$.data.items[0].amount").value("0.00090000"));

        UserAccount outsider = users.insert(new NewUserAccount(
                "outsider-log-" + UUID.randomUUID() + "@example.com", "Outsider"));
        mvc.perform(get("/v1/console/workspaces/{id}/request-logs", workspace.id())
                        .header(UserPrincipal.HEADER, outsider.id()))
                .andExpect(status().isForbidden());
    }
}
