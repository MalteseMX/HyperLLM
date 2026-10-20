package app.maltese.hyperllm.admin.config;

import app.maltese.hyperllm.admin.security.AdminAuthInterceptor;
import app.maltese.hyperllm.domain.account.AdminAccountRepository;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.web.servlet.config.annotation.InterceptorRegistry;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;

@Configuration
@Profile("local")
public class LocalAdminAuthConfiguration implements WebMvcConfigurer {

    private final AdminAccountRepository adminAccounts;

    public LocalAdminAuthConfiguration(AdminAccountRepository adminAccounts) {
        this.adminAccounts = adminAccounts;
    }

    @Override
    public void addInterceptors(InterceptorRegistry registry) {
        registry.addInterceptor(new AdminAuthInterceptor(adminAccounts))
                .addPathPatterns("/v1/admin/**")
                .excludePathPatterns("/v1/admin/auth/**")
                .order(0);
    }
}
