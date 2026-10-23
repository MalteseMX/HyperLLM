package app.maltese.hyperllm.console;

import app.maltese.hyperllm.common.auth.Totp;
import app.maltese.hyperllm.console.auth.UserAuthService;
import app.maltese.hyperllm.console.web.RequestIdFilter;
import app.maltese.hyperllm.domain.account.NewUserAccount;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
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

@SpringBootTest(classes = ConsoleApplication.class)
@ActiveProfiles("local")
@Testcontainers
class ConsoleAuthTest {

    private static final byte[] KEY = new byte[32];

    static {
        java.util.Arrays.fill(KEY, (byte) 6);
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
    private UserAccountRepository users;
    @Autowired
    private UserAuthService auth;

    private MockMvc mvc;
    private String email;
    private String password;

    @BeforeEach
    void setUp() {
        mvc = MockMvcBuilders.webAppContextSetup(webContext)
                .addFilters(new RequestIdFilter())
                .build();
        email = "user-auth-" + UUID.randomUUID() + "@example.com";
        password = "correct-horse-battery";
        UserAccount account = users.insert(new NewUserAccount(email, "Auth User"));
        auth.createCredential(account.id(), password);
    }

    @Test
    void loginRefreshAndMeWork() throws Exception {
        String body = login(password, null);
        String access = JsonPath.read(body, "$.data.accessToken");
        String refresh = JsonPath.read(body, "$.data.refreshToken");

        mvc.perform(get("/v1/console/me")
                        .header("Authorization", "Bearer " + access))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.email").value(email))
                .andExpect(jsonPath("$.data.totpEnabled").value(false));

        mvc.perform(post("/v1/console/auth/refresh")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"refreshToken":"%s"}
                                """.formatted(refresh)))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.accessToken").isNotEmpty());
    }

    @Test
    void totpLoginWorks() throws Exception {
        String access = JsonPath.read(login(password, null), "$.data.accessToken");
        MvcResult setup = mvc.perform(post("/v1/console/auth/totp/setup")
                        .header("Authorization", "Bearer " + access))
                .andExpect(status().isOk())
                .andReturn();
        String secret = JsonPath.read(
                setup.getResponse().getContentAsString(), "$.data.secret");
        String code = Totp.code(secret, Instant.now());

        mvc.perform(post("/v1/console/auth/totp/confirm")
                        .header("Authorization", "Bearer " + access)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"code":"%s"}
                                """.formatted(code)))
                .andExpect(status().isOk());

        mvc.perform(get("/v1/console/me")
                        .header("Authorization", "Bearer " + access))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.totpEnabled").value(true));

        for (int attempt = 0; attempt < 10; attempt++) {
            mvc.perform(post("/v1/console/auth/login")
                            .contentType(MediaType.APPLICATION_JSON)
                            .content("""
                                    {"email":"%s","password":"%s"}
                                    """.formatted(email, password)))
                    .andExpect(status().isPreconditionRequired())
                    .andExpect(jsonPath("$.code").value("second_factor_required"));
        }

        mvc.perform(post("/v1/console/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"%s","password":"%s","totpCode":"%s"}
                                """.formatted(email, password, code)))
                .andExpect(status().isOk());
    }

    private String login(String password, String totpCode) throws Exception {
        String totp = totpCode == null ? "" : ",\"totpCode\":\"" + totpCode + "\"";
        MvcResult result = mvc.perform(post("/v1/console/auth/login")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"email":"%s","password":"%s"%s}
                                """.formatted(email, password, totp)))
                .andExpect(status().isOk())
                .andReturn();
        return result.getResponse().getContentAsString();
    }
}
