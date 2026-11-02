package app.maltese.hyperllm.gateway.logging;

import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.common.kafka.KafkaTopics;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.stereotype.Service;
import tools.jackson.databind.ObjectMapper;

@Service
public class KafkaRequestLogPublisher implements RequestLogPublisher {

    private static final Logger log = LoggerFactory.getLogger(KafkaRequestLogPublisher.class);

    private final KafkaTemplate<String, String> kafka;
    private final ObjectMapper objectMapper;

    public KafkaRequestLogPublisher(
            KafkaTemplate<String, String> kafka,
            ObjectMapper objectMapper
    ) {
        this.kafka = kafka;
        this.objectMapper = objectMapper;
    }

    @Override
    public void publish(RequestLogEvent event) {
        if (event == null) {
            return;
        }
        try {
            String key = event.workspaceId().toString();
            String payload = objectMapper.writeValueAsString(event);
            kafka.send(KafkaTopics.USAGE, key, payload)
                    .whenComplete((result, error) -> {
                        if (error != null) {
                            log.warn("Failed to publish request log {} to Kafka: {}",
                                    event.requestId(), error.getMessage());
                        }
                    });
        } catch (RuntimeException e) {
            log.warn("Failed to serialize/send request log {}: {}",
                    event.requestId(), e.getMessage());
        }
    }
}
