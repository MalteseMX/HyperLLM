package app.maltese.hyperllm.worker.kafka;

import app.maltese.hyperllm.common.kafka.KafkaTopics;
import app.maltese.hyperllm.worker.billing.DebeziumLedgerEventParser;
import app.maltese.hyperllm.worker.billing.LedgerEvent;
import app.maltese.hyperllm.worker.billing.RedisWalletAdjuster;
import app.maltese.hyperllm.worker.billing.WorkerBillingService;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.support.Acknowledgment;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
import java.util.List;

@Component
public class LedgerBillingListener {

    private final DebeziumLedgerEventParser parser;
    private final WorkerBillingService billing;
    private final RedisWalletAdjuster redis;

    public LedgerBillingListener(
            DebeziumLedgerEventParser parser,
            WorkerBillingService billing,
            RedisWalletAdjuster redis
    ) {
        this.parser = parser;
        this.billing = billing;
        this.redis = redis;
    }

    @KafkaListener(
            topics = KafkaTopics.BILLING,
            groupId = "${hyperllm.worker.billing-group:hyperllm.worker.hyperllm.billing.v1}")
    public void onBatch(
            List<ConsumerRecord<String, String>> records,
            Acknowledgment acknowledgment
    ) {
        List<LedgerEvent> events = new ArrayList<>(records.size());
        for (ConsumerRecord<String, String> record : records) {
            parser.parse(record.value()).ifPresent(events::add);
        }
        redis.adjust(billing.applyBatch(events));
        acknowledgment.acknowledge();
    }
}
