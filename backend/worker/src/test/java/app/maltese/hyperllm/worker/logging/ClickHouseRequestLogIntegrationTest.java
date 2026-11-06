package app.maltese.hyperllm.worker.logging;

import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import app.maltese.hyperllm.common.clickhouse.RequestLogPage;
import app.maltese.hyperllm.common.clickhouse.RequestLogQuery;
import app.maltese.hyperllm.common.event.RequestLogEvent;
import app.maltese.hyperllm.common.kafka.KafkaTopics;
import app.maltese.hyperllm.worker.kafka.RequestLogListener;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.springframework.kafka.support.Acknowledgment;
import org.testcontainers.containers.GenericContainer;
import org.testcontainers.containers.wait.strategy.Wait;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import tools.jackson.databind.json.JsonMapper;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.List;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;

@Testcontainers
class ClickHouseRequestLogIntegrationTest {

    @Container
    static final GenericContainer<?> CLICKHOUSE = new GenericContainer<>("clickhouse/clickhouse-server:25.8")
            .withEnv("CLICKHOUSE_DB", "hyperllm")
            .withEnv("CLICKHOUSE_USER", "hyperllm")
            .withEnv("CLICKHOUSE_PASSWORD", "hyperllm")
            .withEnv("CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT", "1")
            .withExposedPorts(8123)
            .waitingFor(Wait.forHttp("/ping").forStatusCode(200));

    private static ClickHouseRequestLogStore store;
    private static JsonMapper mapper;

    @BeforeAll
    static void setUp() {
        mapper = JsonMapper.builder().build();
        String url = "http://" + CLICKHOUSE.getHost() + ":" + CLICKHOUSE.getMappedPort(8123);
        store = new ClickHouseRequestLogStore(url, "hyperllm", "hyperllm", "hyperllm", mapper);
        store.ensureSchema();
    }

    @Test
    void sinksKafkaBatchToClickHouseAndQueriesArbitraryTimeRange() {
        UUID workspaceA = UUID.randomUUID();
        UUID workspaceB = UUID.randomUUID();
        UUID project1 = UUID.randomUUID();
        UUID project2 = UUID.randomUUID();

        RequestLogEvent e1 = new RequestLogEvent(
                UUID.randomUUID(),
                Instant.parse("2026-01-15T10:00:00.123Z"),
                workspaceA, project1, UUID.randomUUID(), UUID.randomUUID(),
                "anthropic_messages", "openai_chat", "claude-sonnet",
                UUID.randomUUID(), "gpt-5", true, 200, RequestLogEvent.OUTCOME_SUCCESS, null,
                42, 1250, 1000, 250, 800, 0, "upstream", new BigDecimal("0.00450000"), "USD",
                true, false, "zdr", "hyperllm-archive", "zdr/dt=2026-01-15/gw-1-seg.seg", 4096L, 512);
        RequestLogEvent e2 = new RequestLogEvent(
                UUID.randomUUID(),
                Instant.parse("2026-06-20T12:30:00.456Z"),
                workspaceA, project2, UUID.randomUUID(), UUID.randomUUID(),
                "openai_chat", "openai_chat", "gpt-5",
                UUID.randomUUID(), "gpt-5", false, 502, RequestLogEvent.OUTCOME_ERROR, "upstream_error",
                310, 310, 0, 0, 0, 0, null, BigDecimal.ZERO, "USD");
        RequestLogEvent e3 = new RequestLogEvent(
                UUID.randomUUID(),
                Instant.parse("2026-06-20T12:35:00.789Z"),
                workspaceA, project1, UUID.randomUUID(), UUID.randomUUID(),
                "anthropic_messages", "openai_chat", "claude-sonnet",
                UUID.randomUUID(), "gpt-5", true, 499, RequestLogEvent.OUTCOME_CANCELED, "cancelled",
                55, 640, 0, 0, 0, 0, null, BigDecimal.ZERO, "USD");
        RequestLogEvent otherTenant = new RequestLogEvent(
                UUID.randomUUID(),
                Instant.parse("2026-06-20T12:36:00.000Z"),
                workspaceB, UUID.randomUUID(), UUID.randomUUID(), UUID.randomUUID(),
                "openai_chat", "openai_chat", "gpt-5",
                UUID.randomUUID(), "gpt-5", false, 200, RequestLogEvent.OUTCOME_SUCCESS, null,
                15, 100, 50, 20, 0, 0, "upstream", new BigDecimal("0.00010000"), "USD");

        RequestLogListener listener = new RequestLogListener(mapper, store);
        Acknowledgment ack = mock(Acknowledgment.class);
        List<ConsumerRecord<String, String>> records = List.of(e1, e2, e3, otherTenant).stream()
                .map(ev -> new ConsumerRecord<>(
                        KafkaTopics.USAGE, 0, 0L, ev.workspaceId().toString(), mapper.writeValueAsString(ev)))
                .toList();

        listener.onBatch(records, ack);
        verify(ack).acknowledge();

        // Arbitrary time range across months: workspaceA has 3 entries ordered newest first; page size 2 sets hasMore=true.
        RequestLogPage firstPage = store.query(new RequestLogQuery(
                workspaceA,
                Instant.parse("2026-01-01T00:00:00Z"),
                Instant.parse("2026-12-31T23:59:59Z"),
                null, null, null, 2, 0));
        assertThat(firstPage.items()).hasSize(2);
        assertThat(firstPage.hasMore()).isTrue();
        assertThat(firstPage.items().get(0).requestId()).isEqualTo(e3.requestId());
        assertThat(firstPage.items().get(1).requestId()).isEqualTo(e2.requestId());

        // Second page returns the January entry and hasMore=false.
        RequestLogPage secondPage = store.query(new RequestLogQuery(
                workspaceA,
                Instant.parse("2026-01-01T00:00:00Z"),
                Instant.parse("2026-12-31T23:59:59Z"),
                null, null, null, 2, 2));
        assertThat(secondPage.items()).hasSize(1);
        assertThat(secondPage.hasMore()).isFalse();
        RequestLogEvent jan = secondPage.items().get(0);
        assertThat(jan.requestId()).isEqualTo(e1.requestId());
        assertThat(jan.amount()).isEqualByComparingTo("0.00450000");
        assertThat(jan.ttftMs()).isEqualTo(42);
        assertThat(jan.durationMs()).isEqualTo(1250);
        assertThat(jan.cacheReadTokens()).isEqualTo(800);
        assertThat(jan.zdr()).isTrue();
        assertThat(jan.riskFlagged()).isFalse();
        assertThat(jan.retentionTier()).isEqualTo("zdr");
        assertThat(jan.archivePointer()).isNotNull();
        assertThat(jan.archivePointer().bucket()).isEqualTo("hyperllm-archive");
        assertThat(jan.archivePointer().key()).isEqualTo("zdr/dt=2026-01-15/gw-1-seg.seg");
        assertThat(jan.archivePointer().offset()).isEqualTo(4096L);
        assertThat(jan.archivePointer().length()).isEqualTo(512);

        // Lookup by requestId returns the exact record with its archive pointer.
        assertThat(store.findByRequestId(workspaceA, e1.requestId()))
                .isPresent()
                .get()
                .satisfies(found -> {
                    assertThat(found.archivePointer()).isEqualTo(jan.archivePointer());
                    assertThat(found.zdr()).isTrue();
                });
        assertThat(store.findByRequestId(workspaceB, e1.requestId())).isEmpty();

        // Filter by model + outcome + project.
        RequestLogPage filtered = store.query(new RequestLogQuery(
                workspaceA,
                Instant.parse("2026-06-01T00:00:00Z"),
                Instant.parse("2026-07-01T00:00:00Z"),
                "gpt-5", RequestLogEvent.OUTCOME_ERROR, project2, 10, 0));
        assertThat(filtered.items()).hasSize(1);
        assertThat(filtered.items().get(0).requestId()).isEqualTo(e2.requestId());
        assertThat(filtered.items().get(0).errorType()).isEqualTo("upstream_error");
    }
}
