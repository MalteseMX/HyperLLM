package app.maltese.hyperllm.console.config;

import app.maltese.hyperllm.console.security.UserAuthInterceptor;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.web.servlet.config.annotation.InterceptorRegistry;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;

@Configuration
@Profile("local")
public class LocalConsoleAuthConfiguration implements WebMvcConfigurer {

    private final UserAccountRepository users;

    public LocalConsoleAuthConfiguration(UserAccountRepository users) {
        this.users = users;
    }

    @Override
    public void addInterceptors(InterceptorRegistry registry) {
        registry.addInterceptor(new UserAuthInterceptor(users))
                .addPathPatterns("/v1/console/**")
                .excludePathPatterns("/v1/console/auth/**")
                .order(0);
    }
}
