package app.maltese.hyperllm.console.config;

import app.maltese.hyperllm.console.auth.UserAuthProperties;
import app.maltese.hyperllm.console.auth.UserAuthService;
import app.maltese.hyperllm.console.security.UserSessionAuthInterceptor;
import app.maltese.hyperllm.console.web.RequestIdFilter;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.Ordered;
import org.springframework.web.servlet.config.annotation.InterceptorRegistry;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;

@Configuration
@EnableConfigurationProperties(UserAuthProperties.class)
public class ConsoleWebConfiguration implements WebMvcConfigurer {

    private final UserAuthService auth;

    public ConsoleWebConfiguration(UserAuthService auth) {
        this.auth = auth;
    }

    @Bean
    public FilterRegistrationBean<RequestIdFilter> requestIdFilter() {
        FilterRegistrationBean<RequestIdFilter> registration =
                new FilterRegistrationBean<>(new RequestIdFilter());
        registration.setOrder(Ordered.HIGHEST_PRECEDENCE);
        registration.addUrlPatterns("/*");
        return registration;
    }

    @Override
    public void addInterceptors(InterceptorRegistry registry) {
        registry.addInterceptor(new UserSessionAuthInterceptor(auth))
                .addPathPatterns("/v1/console/**")
                .excludePathPatterns("/v1/console/auth/**")
                .order(1);
    }
}
