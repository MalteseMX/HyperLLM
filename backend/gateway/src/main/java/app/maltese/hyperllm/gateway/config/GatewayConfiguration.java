package app.maltese.hyperllm.gateway.config;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class GatewayConfiguration {

    @Bean
    public ProtocolAdapterRegistry protocolAdapterRegistry() {
        return ProtocolAdapterRegistry.defaults();
    }
}
