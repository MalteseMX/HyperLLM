package app.maltese.hyperllm.common.event;

import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.Map;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class EventEnvelopeTest {

    @Test
    void buildsEnvelope() {
        UUID eventId = UUID.randomUUID();
        EventEnvelope<Map<String, String>> envelope = new EventEnvelope<>(
                eventId,
                EventType.BILLING_LEDGER_APPENDED,
                SchemaVersion.V1,
                Instant.parse("2026-10-14T00:00:00Z"),
                EventProducer.DEBEZIUM,
                UUID.randomUUID(),
                UUID.randomUUID(),
                Map.of("amount", "1.00"));

        assertThat(envelope.eventType().wireValue()).isEqualTo("billing.ledger.appended");
        assertThat(envelope.producer().wireValue()).isEqualTo("debezium");
        assertThat(envelope.payload()).containsEntry("amount", "1.00");
    }

    @Test
    void rejectsInvalidSchemaVersion() {
        assertThatThrownBy(() -> new EventEnvelope<>(
                UUID.randomUUID(),
                EventType.USAGE_RECORDED,
                0,
                Instant.now(),
                EventProducer.GATEWAY,
                null,
                null,
                Map.of()))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsMissingPayload() {
        assertThatThrownBy(() -> new EventEnvelope<>(
                UUID.randomUUID(),
                EventType.USAGE_RECORDED,
                SchemaVersion.V1,
                Instant.now(),
                EventProducer.GATEWAY,
                null,
                null,
                null))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
