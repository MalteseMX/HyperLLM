package app.maltese.hyperllm.admin;

import app.maltese.hyperllm.admin.auth.AdminAuthService;
import app.maltese.hyperllm.admin.web.RequestIdFilter;
import app.maltese.hyperllm.common.auth.Totp;
import app.maltese.hyperllm.domain.account.AdminAccount;
import app.maltese.hyperllm.domain.account.AdminAccountRepository;
import app.maltese.hyperllm.domain.account.NewAdminAccount;
import com.jayway.jsonpath.JsonPath;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.MediaType;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.context.WebApplicationContext;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;

import java.time.Instant;
import java.util.Base64;
import java.util.UUID;

import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

@SpringBootTest(classes = AdminApplication.class)
@ActiveProfiles("local")
@Testcontainers
class AdminAuthTest {

    private static final byte[] KEY = new byte[32];

    static {
        java.util.Arrays.fill(KEY, (byte) 5);
    }

    @Container
    static final PostgreSQLContainer POSTGRES = new PostgreSQLContainer("postgres:18");

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("spring.datasource.url", POSTGRES::getJdbcUrl);
        registry.add("spring.datasource.username", POSTGRES::getUsername);
        registry.add("spring.datasource.password", POSTGRES::getPassword);
        registry.add("hyperllm.credentials.key",
                () -> Base64.getEncoder().encodeToString(KEY));
    }

    @Autowired
    private WebApplicationContext webContext;
    @Autowired
    private AdminAccountRepository admins;
    @Autowired
    private AdminAuthService auth;

    private MockMvc mvc;
    private String email;
    private String password;

    @BeforeEach
    void setUp() {
        mvc = MockMvcBuilders.webAppContextSetup(webContext)
                .addFilters(new RequestIdFilter())
                .build();
        email = "auth-" + UUID.randomUUID() + "@example.com";
        password = "correct-horse-battery";
        AdminAccount account = admins.insert(
                new NewAdminAccount(email, "Auth Admin", "admin"));
        auth.createCredential(account.id(), password);
    }

    @Test
    void loginReturnsAccessAndRefreshTokens() throws Exception {
        String access = login(password, null);
        String refresh = JsonPath.read(loginBody(password, null), "$.data.refreshToken");

        mvc.perform(get("/v1/admin/admins/me")
                        .header("Authorization", "Bearer " + access))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.email").value(email))
                .andExpect(jsonPath("$.data.totpEnabled").value(false));

        mvc.perform(post("/v1/admin/auth/refresh")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"refreshToken":"%s"}
                                """.formatted(refresh)))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.accessToken").isNotEmpty())
                .andExpect(jsonPath("$.data.refreshToken").isNotEmpty());
    }

    @Test
    void wrongPasswordIsRejected() throws Exception {
        mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(loginJson("wrong-password", null)))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void totpAndRecoveryCodesWork() throws Exception {
        String access = login(password, null);
        MvcResult setup = mvc.perform(post("/v1/admin/auth/totp/setup")
                        .header("Authorization", "Bearer " + access))
                .andExpect(status().isOk())
                .andReturn();
        String secret = JsonPath.read(
                setup.getResponse().getContentAsString(), "$.data.secret");
        String code = Totp.code(secret, Instant.now());

        MvcResult confirm = mvc.perform(post("/v1/admin/auth/totp/confirm")
                        .header("Authorization", "Bearer " + access)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"code":"%s"}
                                """.formatted(code)))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.codes").isArray())
                .andReturn();
        String recovery = JsonPath.read(
                confirm.getResponse().getContentAsString(), "$.data.codes[0]");

        mvc.perform(get("/v1/admin/admins/me")
                        .header("Authorization", "Bearer " + access))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.totpEnabled").value(true));

        // Asking for the next login step must neither create a session nor lock the account.
        for (int attempt = 0; attempt < 10; attempt++) {
            mvc.perform(post("/v1/admin/auth/login")
                            .contentType(MediaType.APPLICATION_JSON)
                            .content(loginJson(password, null)))
                    .andExpect(status().is(428))
                    .andExpect(jsonPath("$.code").value("second_factor_required"))
                    .andExpect(jsonPath("$.data.accessToken").doesNotExist());
        }
        mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(loginJson(password, " ")))
                .andExpect(status().is(428));
        mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(loginJson("wrong-password", null)))
                .andExpect(status().isUnauthorized());
        mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(loginJson(password, "invalid")))
                .andExpect(status().isUnauthorized());

        mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(loginJson(password, code)))
                .andExpect(status().isOk());

        mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"%s","password":"%s","recoveryCode":"%s"}
                                """.formatted(email, password, recovery)))
                .andExpect(status().isOk());

        mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"%s","password":"%s","recoveryCode":"%s"}
                                """.formatted(email, password, recovery)))
                .andExpect(status().isUnauthorized());
    }

    private String login(String password, String totpCode) throws Exception {
        return JsonPath.read(loginBody(password, totpCode), "$.data.accessToken");
    }

    private String loginBody(String password, String totpCode) throws Exception {
        MvcResult result = mvc.perform(post("/v1/admin/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(loginJson(password, totpCode)))
                .andExpect(status().isOk())
                .andReturn();
        return result.getResponse().getContentAsString();
    }

    private String loginJson(String password, String totpCode) {
        String totp = totpCode == null ? "" : ",\"totpCode\":\"" + totpCode + "\"";
        return """
                {"email":"%s","password":"%s"%s}
                """.formatted(email, password, totp);
    }
}
