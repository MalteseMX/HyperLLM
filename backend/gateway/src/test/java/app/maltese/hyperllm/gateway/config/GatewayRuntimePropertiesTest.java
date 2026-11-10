package app.maltese.hyperllm.gateway.config;

import app.maltese.hyperllm.gateway.upstream.UpstreamClient;
import org.junit.jupiter.api.Test;

import java.time.Duration;

import static org.assertj.core.api.Assertions.assertThat;

class GatewayRuntimePropertiesTest {

    @Test
    void defaultsAndCustomUpstreamPoolConfigurationAreAccepted() {
        GatewayRuntimeProperties properties = new GatewayRuntimeProperties();
        assertThat(properties.getUpstreamMaxConnections()).isEqualTo(512);
        assertThat(properties.getUpstreamPendingAcquireTimeout()).isEqualTo(Duration.ofSeconds(10));

        properties.setUpstreamMaxConnections(4096);
        properties.setUpstreamPendingAcquireTimeout(Duration.ofSeconds(15));
        assertThat(properties.getUpstreamMaxConnections()).isEqualTo(4096);
        assertThat(properties.getUpstreamPendingAcquireTimeout()).isEqualTo(Duration.ofSeconds(15));

        UpstreamClient client = new UpstreamClient("", "v1", properties);
        assertThat(client).isNotNull();
    }
}
