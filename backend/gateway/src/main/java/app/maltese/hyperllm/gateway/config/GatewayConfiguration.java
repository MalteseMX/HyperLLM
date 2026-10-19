package app.maltese.hyperllm.gateway.config;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
@EnableConfigurationProperties({EstimateProperties.class, GatewayRuntimeProperties.class})
public class GatewayConfiguration {

    @Bean
    public ProtocolAdapterRegistry protocolAdapterRegistry() {
        return ProtocolAdapterRegistry.defaults();
    }
}
