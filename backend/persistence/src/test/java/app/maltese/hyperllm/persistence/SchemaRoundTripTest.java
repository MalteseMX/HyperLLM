package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.account.AdminAccount;
import app.maltese.hyperllm.domain.account.AdminAccountStatus;
import app.maltese.hyperllm.domain.account.NewAdminAccount;
import app.maltese.hyperllm.domain.account.NewUserAccount;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.apikey.ApiKey;
import app.maltese.hyperllm.domain.apikey.NewApiKey;
import app.maltese.hyperllm.domain.audit.AuditActor;
import app.maltese.hyperllm.domain.audit.AuditLog;
import app.maltese.hyperllm.domain.audit.NewAuditLog;
import app.maltese.hyperllm.domain.billing.LedgerDirection;
import app.maltese.hyperllm.domain.billing.LedgerEntry;
import app.maltese.hyperllm.domain.billing.LedgerKind;
import app.maltese.hyperllm.domain.billing.NewLedgerEntry;
import app.maltese.hyperllm.domain.billing.NewPriceVersion;
import app.maltese.hyperllm.domain.billing.NewWallet;
import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.billing.UsageSource;
import app.maltese.hyperllm.domain.billing.Wallet;
import app.maltese.hyperllm.domain.billing.WalletBalance;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.DownstreamModel;
import app.maltese.hyperllm.domain.catalog.ModelGroup;
import app.maltese.hyperllm.domain.catalog.NewDownstreamModel;
import app.maltese.hyperllm.domain.catalog.NewModelGroup;
import app.maltese.hyperllm.domain.catalog.NewProvider;
import app.maltese.hyperllm.domain.catalog.NewProviderModel;
import app.maltese.hyperllm.domain.catalog.NewRoute;
import app.maltese.hyperllm.domain.catalog.Provider;
import app.maltese.hyperllm.domain.catalog.ProviderModel;
import app.maltese.hyperllm.domain.catalog.Route;
import app.maltese.hyperllm.domain.catalog.RoutingStrategy;
import app.maltese.hyperllm.domain.catalog.UpstreamProtocol;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.EncryptedCredential;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.ModelCapabilities;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.domain.shared.TokenUsage;
import app.maltese.hyperllm.domain.tenancy.NewProject;
import app.maltese.hyperllm.domain.tenancy.NewWorkspace;
import app.maltese.hyperllm.domain.tenancy.NewWorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.Project;
import app.maltese.hyperllm.domain.tenancy.Workspace;
import app.maltese.hyperllm.domain.tenancy.WorkspaceMember;
import app.maltese.hyperllm.domain.tenancy.WorkspaceRole;
import org.flywaydb.core.Flyway;
import org.jooq.DSLContext;
import org.jooq.SQLDialect;
import org.jooq.impl.DSL;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.postgresql.ds.PGSimpleDataSource;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;
import tools.jackson.databind.json.JsonMapper;

import java.math.BigDecimal;
import java.net.URI;
import java.time.Instant;
import java.util.Map;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

@Testcontainers
class SchemaRoundTripTest {

    @Container
    static final PostgreSQLContainer POSTGRES = new PostgreSQLContainer("postgres:18");

    private static JooqUserAccountRepository userAccounts;
    private static JooqAdminAccountRepository adminAccounts;
    private static JooqWorkspaceRepository workspaces;
    private static JooqProjectRepository projects;
    private static JooqApiKeyRepository apiKeys;
    private static JooqProviderRepository providers;
    private static JooqModelCatalogRepository catalog;
    private static JooqPriceVersionRepository prices;
    private static JooqWalletRepository wallets;
    private static JooqLedgerRepository ledger;
    private static JooqAuditLogRepository auditLogs;

    @BeforeAll
    static void setUp() {
        PGSimpleDataSource dataSource = new PGSimpleDataSource();
        dataSource.setUrl(POSTGRES.getJdbcUrl());
        dataSource.setUser(POSTGRES.getUsername());
        dataSource.setPassword(POSTGRES.getPassword());

        Flyway.configure()
                .dataSource(dataSource)
                .locations("classpath:db/migration")
                .load()
                .migrate();

        DSLContext dsl = DSL.using(dataSource, SQLDialect.POSTGRES);
        JsonMapper mapper = JsonMapper.builder().build();

        userAccounts = new JooqUserAccountRepository(dsl);
        adminAccounts = new JooqAdminAccountRepository(dsl);
        workspaces = new JooqWorkspaceRepository(dsl);
        projects = new JooqProjectRepository(dsl);
        apiKeys = new JooqApiKeyRepository(dsl);
        providers = new JooqProviderRepository(dsl, mapper);
        catalog = new JooqModelCatalogRepository(dsl, mapper);
        prices = new JooqPriceVersionRepository(dsl);
        wallets = new JooqWalletRepository(dsl);
        ledger = new JooqLedgerRepository(dsl);
        auditLogs = new JooqAuditLogRepository(dsl, mapper);
    }

    @Test
    void roundTripsEverySchemaTable() {
        UserAccount user = userAccounts.insert(new NewUserAccount("user@example.com", "User"));
        AdminAccount admin = adminAccounts.insert(
                new NewAdminAccount("admin@example.com", "Admin", "admin"));
        assertThat(admin.status()).isEqualTo(AdminAccountStatus.ACTIVE);
        assertThat(user.email()).isEqualTo("user@example.com");

        Workspace workspace = workspaces.insert(new NewWorkspace("Acme", "acme"));
        WorkspaceMember member = workspaces.addMember(
                new NewWorkspaceMember(workspace.id(), user.id(), WorkspaceRole.OWNER));
        assertThat(workspaces.listForUser(user.id())).containsExactly(workspace);
        assertThat(member.role()).isEqualTo(WorkspaceRole.OWNER);

        Project project = projects.insert(new NewProject(workspace.id(), "Default", "default"));
        assertThat(projects.findByWorkspaceAndSlug(workspace.id(), "default")).contains(project);

        ApiKey apiKey = apiKeys.insert(new NewApiKey(
                workspace.id(), project.id(), "default", "hlm_abc", "hash-1", null));
        assertThat(apiKeys.findByKeyHash("hash-1")).contains(apiKey);

        Provider provider = providers.insert(new NewProvider(
                "openai",
                URI.create("https://api.openai.com"),
                new EncryptedCredential("ciphertext", "v1")));
        ProviderModel providerModel = providers.insertModel(new NewProviderModel(
                provider.id(),
                "gpt-5",
                UpstreamProtocol.OPENAI_CHAT,
                new ModelCapabilities(JsonObject.of(Map.of("streaming", true)))));
        assertThat(providerModel.capabilities().value().values())
                .containsEntry("streaming", true);

        ModelGroup modelGroup = catalog.insertGroup(
                new NewModelGroup("smart", "smart models", RoutingStrategy.PRIORITY_WEIGHTED));
        DownstreamModel downstream = catalog.insertDownstream(new NewDownstreamModel(
                modelGroup.id(), "smart-chat", "Smart Chat", ModelCapabilities.empty()));
        Route route = catalog.insertRoute(new NewRoute(
                downstream.id(), providerModel.id(), 10, 100, 50));
        assertThat(route.status()).isEqualTo(CatalogStatus.ACTIVE);
        assertThat(catalog.listRoutes(downstream.id())).containsExactly(route);

        CurrencyCode usd = CurrencyCode.of("USD");
        PriceVersion price = prices.insert(new NewPriceVersion(
                PriceScope.DOWNSTREAM,
                downstream.id(),
                null,
                usd,
                Money.of("1", "USD"),
                Money.of("2", "USD"),
                Money.of("0.1", "USD"),
                Money.of("0.2", "USD"),
                Instant.now()));
        assertThat(prices.findEffective(
                PriceScope.DOWNSTREAM, downstream.id(), Instant.now().plusSeconds(60)))
                .contains(price);

        Wallet wallet = wallets.insert(new NewWallet(workspace.id(), usd));
        assertThat(wallets.findByWorkspaceId(workspace.id())).contains(wallet);

        UUID requestId = UUID.randomUUID();
        NewLedgerEntry newEntry = new NewLedgerEntry(
                requestId,
                wallet.id(),
                workspace.id(),
                price.id(),
                LedgerKind.REQUEST,
                LedgerDirection.DEBIT,
                new TokenUsage(1_000, 500, 100, 50),
                UsageSource.UPSTREAM,
                new BigDecimal("0.001"),
                new BigDecimal("0.002"));
        LedgerEntry entry = ledger.append(newEntry);
        LedgerEntry replayed = ledger.append(newEntry);

        assertThat(entry.id().version()).isEqualTo(7);
        assertThat(entry.seq()).isPositive();
        assertThat(replayed.id()).isEqualTo(entry.id());
        assertThat(replayed.seq()).isEqualTo(entry.seq());
        assertThat(ledger.findByWalletAfterSeq(wallet.id(), 0, 10)).containsExactly(entry);

        assertThat(wallets.applyLedger(wallet.id(), entry.seq(), entry.amount())).isTrue();
        assertThat(wallets.applyLedger(wallet.id(), entry.seq(), entry.amount())).isFalse();

        WalletBalance balance = wallets.findBalance(wallet.id()).orElseThrow();
        assertThat(balance.balance()).isEqualByComparingTo("-0.002");
        assertThat(balance.version()).isEqualTo(1);
        assertThat(balance.lastAppliedLedgerSeq()).isEqualTo(entry.seq());

        AuditLog auditLog = auditLogs.append(new NewAuditLog(
                workspace.id(),
                new AuditActor.User(user.id()),
                "create",
                "api_key",
                apiKey.id().toString(),
                null,
                JsonObject.of(Map.of("name", "default")),
                "127.0.0.1"));
        assertThat(auditLog.actor()).isEqualTo(new AuditActor.User(user.id()));
        assertThat(auditLog.after().values()).containsEntry("name", "default");
        assertThat(auditLog.ip()).isEqualTo("127.0.0.1");
        assertThat(auditLogs.listByUser(user.id(), 10, 0)).containsExactly(auditLog);
    }
}
