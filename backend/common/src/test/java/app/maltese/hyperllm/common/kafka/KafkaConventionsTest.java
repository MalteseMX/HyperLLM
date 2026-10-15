package app.maltese.hyperllm.common.kafka;

import org.junit.jupiter.api.Test;

import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class KafkaConventionsTest {

    @Test
    void exposesV1Topics() {
        assertThat(KafkaTopics.ALL).containsExactlyInAnyOrder(
                "hyperllm.usage.v1",
                "hyperllm.billing.v1",
                "hyperllm.config.v1",
                "hyperllm.audit.v1",
                "hyperllm.health.v1");
    }

    @Test
    void buildsConsumerGroups() {
        assertThat(KafkaConsumerGroups.forService("worker", KafkaTopics.BILLING))
                .isEqualTo("hyperllm.worker.hyperllm.billing.v1");
        assertThat(KafkaConsumerGroups.worker(KafkaTopics.USAGE))
                .isEqualTo("hyperllm.worker.hyperllm.usage.v1");
    }

    @Test
    void buildsPartitionKeys() {
        UUID id = UUID.fromString("00000000-0000-0000-0000-000000000001");

        assertThat(KafkaPartitionKeys.wallet(id)).isEqualTo(id.toString());
        assertThat(KafkaPartitionKeys.workspace(id)).isEqualTo(id.toString());
        assertThat(KafkaPartitionKeys.provider(id)).isEqualTo(id.toString());
        assertThat(KafkaPartitionKeys.fixed("config")).isEqualTo("config");
    }

    @Test
    void rejectsBlankPartitionKey() {
        assertThatThrownBy(() -> KafkaPartitionKeys.fixed(" "))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
