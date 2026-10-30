package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.common.event.BillingSettlementEvent;
import app.maltese.hyperllm.common.kafka.KafkaTopics;
import app.maltese.hyperllm.gateway.config.GatewayRuntimeProperties;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.kafka.support.SendResult;
import tools.jackson.databind.json.JsonMapper;

import java.math.BigDecimal;
import java.nio.file.Path;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.atomic.AtomicBoolean;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class BillingEventWalAndPublisherTest {

    @TempDir
    Path tempDir;

    @Test
    @SuppressWarnings("unchecked")
    void fallsBackToLocalWalOnKafkaFailureBackpressuresAndReplaysOnRecovery() {
        KafkaTemplate<String, String> kafka = mock(KafkaTemplate.class);
        AtomicBoolean kafkaHealthy = new AtomicBoolean(false);
        List<String> delivered = new ArrayList<>();

        when(kafka.send(eq(KafkaTopics.BILLING), anyString(), anyString()))
                .thenAnswer(invocation -> {
                    String payload = invocation.getArgument(2);
                    if (!kafkaHealthy.get()) {
                        return CompletableFuture.<SendResult<String, String>>failedFuture(
                                new RuntimeException("kafka broker down"));
                    }
                    delivered.add(payload);
                    return CompletableFuture.completedFuture(mock(SendResult.class));
                });

        GatewayRuntimeProperties runtime = new GatewayRuntimeProperties();
        runtime.setBillingWalPath(tempDir.resolve("billing.wal").toString());
        runtime.setBillingWalMaxPending(2);
        runtime.setBillingWalReplayInterval(Duration.ofHours(1));

        JsonMapper mapper = JsonMapper.builder().build();
        KafkaBillingEventPublisher publisher = new KafkaBillingEventPublisher(kafka, mapper, runtime);
        try {
            assertThat(publisher.isBackpressured()).isFalse();

            BillingSettlementEvent e1 = sampleEvent(new BigDecimal("0.01000000"));
            BillingSettlementEvent e2 = sampleEvent(new BigDecimal("0.02000000"));
            publisher.publish(e1);
            publisher.publish(e2);

            assertThat(delivered).isEmpty();
            assertThat(publisher.isBackpressured()).isTrue();

            kafkaHealthy.set(true);
            int replayed = publisher.replayWal();
            assertThat(replayed).isEqualTo(2);
            assertThat(publisher.isBackpressured()).isFalse();
            assertThat(delivered).hasSize(2);

            BillingSettlementEvent decoded = mapper.readValue(delivered.get(0), BillingSettlementEvent.class);
            assertThat(decoded.requestId()).isEqualTo(e1.requestId());
            assertThat(decoded.amount()).isEqualByComparingTo("0.01");
        } finally {
            publisher.shutdown();
        }
    }

    private static BillingSettlementEvent sampleEvent(BigDecimal amount) {
        return new BillingSettlementEvent(
                UUID.randomUUID(),
                UUID.randomUUID(),
                UUID.randomUUID(),
                UUID.randomUUID(),
                100,
                50,
                0,
                0,
                "upstream",
                amount,
                amount,
                Instant.now());
    }
}
