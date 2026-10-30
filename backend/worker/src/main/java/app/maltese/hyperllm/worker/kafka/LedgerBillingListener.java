package app.maltese.hyperllm.worker.kafka;

import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.common.kafka.KafkaTopics;
import app.maltese.hyperllm.worker.billing.WorkerBillingService;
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
public class LedgerBillingListener {

    private static final Logger log = LoggerFactory.getLogger(LedgerBillingListener.class);

    private final ObjectMapper objectMapper;
    private final WorkerBillingService billing;

    public LedgerBillingListener(
            ObjectMapper objectMapper,
            WorkerBillingService billing
    ) {
        this.objectMapper = objectMapper;
        this.billing = billing;
    }

    @KafkaListener(
            topics = KafkaTopics.BILLING,
            groupId = "${hyperllm.worker.billing-group:hyperllm.worker.hyperllm.billing.v1}")
    public void onBatch(
            List<ConsumerRecord<String, String>> records,
            Acknowledgment acknowledgment
    ) {
        List<BillingSettlementEvent> events = new ArrayList<>(records.size());
        for (ConsumerRecord<String, String> record : records) {
            if (record.value() == null || record.value().isBlank()) {
                continue;
            }
            try {
                events.add(objectMapper.readValue(record.value(), BillingSettlementEvent.class));
            } catch (RuntimeException e) {
                log.error("Skipping malformed billing event at partition={} offset={}: {}",
                        record.partition(), record.offset(), e.getMessage());
            }
        }
        billing.applyBatch(events);
        acknowledgment.acknowledge();
    }
}
