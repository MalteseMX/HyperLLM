package app.maltese.hyperllm.admin.config;

import app.maltese.hyperllm.admin.auth.AdminAuthProperties;
import app.maltese.hyperllm.admin.auth.AdminAuthService;
import app.maltese.hyperllm.admin.security.AdminSessionAuthInterceptor;
import app.maltese.hyperllm.admin.web.RequestIdFilter;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.Ordered;
import org.springframework.web.servlet.config.annotation.InterceptorRegistry;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;

@Configuration
@EnableConfigurationProperties(AdminAuthProperties.class)
public class AdminWebConfiguration implements WebMvcConfigurer {

    private final AdminAuthService auth;

    public AdminWebConfiguration(AdminAuthService auth) {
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
        registry.addInterceptor(new AdminSessionAuthInterceptor(auth))
                .addPathPatterns("/v1/admin/**")
                .excludePathPatterns("/v1/admin/auth/**")
                .order(1);
    }
}
