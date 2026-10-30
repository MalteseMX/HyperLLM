package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.common.kafka.KafkaTopics;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import jakarta.annotation.PreDestroy;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.stereotype.Service;
import tools.jackson.databind.ObjectMapper;

import java.nio.file.Path;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;

@Service
public class KafkaBillingEventPublisher implements BillingEventPublisher {

    private static final Logger log = LoggerFactory.getLogger(KafkaBillingEventPublisher.class);

    private final KafkaTemplate<String, String> kafka;
    private final ObjectMapper objectMapper;
    private final BillingEventWal wal;
    private final int maxPending;
    private final ScheduledExecutorService replayExecutor;

    public KafkaBillingEventPublisher(
            KafkaTemplate<String, String> kafka,
            ObjectMapper objectMapper,
            GatewayRuntimeProperties runtime
    ) {
        this.kafka = kafka;
        this.objectMapper = objectMapper;
        this.wal = new BillingEventWal(Path.of(runtime.getBillingWalPath()));
        this.maxPending = Math.max(1, runtime.getBillingWalMaxPending());
        this.replayExecutor = Executors.newSingleThreadScheduledExecutor(runnable -> {
            Thread thread = new Thread(runnable, "billing-wal-replay");
            thread.setDaemon(true);
            return thread;
        });
        long intervalMs = Math.max(500L, runtime.getBillingWalReplayInterval().toMillis());
        this.replayExecutor.scheduleWithFixedDelay(
                this::replayWalSafely, intervalMs, intervalMs, TimeUnit.MILLISECONDS);
    }

    @Override
    public void publish(BillingSettlementEvent event) {
        String key = event.walletId().toString();
        String payload = serialize(event);
        try {
            kafka.send(KafkaTopics.BILLING, key, payload)
                    .whenComplete((result, error) -> {
                        if (error != null) {
                            log.error("Kafka billing publish failed for request {}, writing to local WAL: {}",
                                    event.requestId(), error.getMessage());
                            wal.append(key, payload);
                        }
                    });
        } catch (RuntimeException e) {
            log.error("Synchronous Kafka billing publish failure for request {}, writing to local WAL: {}",
                    event.requestId(), e.getMessage());
            wal.append(key, payload);
        }
    }

    @Override
    public boolean isBackpressured() {
        return wal.pendingCount() >= maxPending;
    }

    public int replayWal() {
        return wal.replay(entry -> {
            try {
                kafka.send(KafkaTopics.BILLING, entry.key(), entry.payload())
                        .get(10, TimeUnit.SECONDS);
                return true;
            } catch (Exception e) {
                log.warn("Billing WAL replay failed, will retry later: {}", e.getMessage());
                return false;
            }
        });
    }

    private void replayWalSafely() {
        try {
            int replayed = replayWal();
            if (replayed > 0) {
                log.info("Replayed {} billing settlement events from local WAL to Kafka", replayed);
            }
        } catch (RuntimeException e) {
            log.error("Unexpected error during billing WAL replay: {}", e.getMessage(), e);
        }
    }

    private String serialize(BillingSettlementEvent event) {
        try {
            return objectMapper.writeValueAsString(event);
        } catch (RuntimeException e) {
            throw new IllegalStateException("could not serialize billing settlement event", e);
        }
    }

    @PreDestroy
    void shutdown() {
        replayExecutor.shutdownNow();
        try {
            kafka.flush();
        } catch (RuntimeException e) {
            log.warn("Kafka flush during shutdown failed: {}", e.getMessage());
        }
        wal.close();
    }
}
