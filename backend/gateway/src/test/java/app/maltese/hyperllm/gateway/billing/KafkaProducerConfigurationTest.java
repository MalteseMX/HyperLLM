package app.maltese.hyperllm.gateway.billing;

import org.apache.kafka.clients.producer.KafkaProducer;
import org.junit.jupiter.api.Test;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.env.YamlPropertySourceLoader;
import org.springframework.boot.kafka.autoconfigure.KafkaProperties;
import org.springframework.core.env.PropertySource;
import org.springframework.core.env.StandardEnvironment;
import org.springframework.core.io.ClassPathResource;

import java.io.IOException;
import java.time.Duration;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

class KafkaProducerConfigurationTest {

    @Test
    void applicationYmlProducerPropertiesConstructValidKafkaProducer() throws IOException {
        YamlPropertySourceLoader loader = new YamlPropertySourceLoader();
        List<PropertySource<?>> sources = loader.load(
                "gateway-application", new ClassPathResource("application.yml"));
        StandardEnvironment environment = new StandardEnvironment();
        for (PropertySource<?> source : sources) {
            environment.getPropertySources().addLast(source);
        }

        KafkaProperties properties = Binder.get(environment)
                .bind("spring.kafka", KafkaProperties.class)
                .get();
        Map<String, Object> configs = properties.buildProducerProperties();
        assertThat(configs).containsEntry("linger.ms", "5");
        assertThat(configs).containsEntry("delivery.timeout.ms", "120000");

        try (KafkaProducer<String, String> producer = new KafkaProducer<>(configs)) {
            assertThat(producer).isNotNull();
            producer.close(Duration.ZERO);
        }
    }
}
