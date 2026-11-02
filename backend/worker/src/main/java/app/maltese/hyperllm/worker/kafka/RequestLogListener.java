package app.maltese.hyperllm.worker.kafka;

import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.common.kafka.KafkaTopics;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.support.Acknowledgment;
import org.springframework.stereotype.Component;
import tools.jackson.databind.ObjectMapper;

import java.util.ArrayList;
import java.util.List;

@Component
public class RequestLogListener {

    private static final Logger log = LoggerFactory.getLogger(RequestLogListener.class);

    private final ObjectMapper objectMapper;
    private final ClickHouseRequestLogStore clickHouse;

    public RequestLogListener(
            ObjectMapper objectMapper,
            ClickHouseRequestLogStore clickHouse
    ) {
        this.objectMapper = objectMapper;
        this.clickHouse = clickHouse;
    }

    @KafkaListener(
            topics = KafkaTopics.USAGE,
            groupId = "${hyperllm.worker.request-log-group:hyperllm.worker.hyperllm.usage.v1}")
    public void onBatch(
            List<ConsumerRecord<String, String>> records,
            Acknowledgment acknowledgment
    ) {
        List<RequestLogEvent> events = new ArrayList<>(records.size());
        for (ConsumerRecord<String, String> record : records) {
            if (record.value() == null || record.value().isBlank()) {
                continue;
            }
            try {
                events.add(objectMapper.readValue(record.value(), RequestLogEvent.class));
            } catch (RuntimeException e) {
                log.error("Skipping malformed request log at partition={} offset={}: {}",
                        record.partition(), record.offset(), e.getMessage());
            }
        }
        if (!events.isEmpty()) {
            clickHouse.insertBatch(events);
        }
        acknowledgment.acknowledge();
    }
}
