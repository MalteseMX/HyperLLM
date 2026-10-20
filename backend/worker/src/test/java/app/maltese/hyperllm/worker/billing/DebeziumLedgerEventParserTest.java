package app.maltese.hyperllm.worker.billing;

import org.junit.jupiter.api.Test;
import tools.jackson.databind.json.JsonMapper;

import java.math.BigDecimal;

import static org.assertj.core.api.Assertions.assertThat;

class DebeziumLedgerEventParserTest {

    private final DebeziumLedgerEventParser parser =
            new DebeziumLedgerEventParser(JsonMapper.builder().build());

    @Test
    void parsesDebeziumAfterImage() {
        String json = """
                {
                  "before": null,
                  "after": {
                    "seq": 7,
                    "wallet_id": "00000000-0000-0000-0000-000000000001",
                    "workspace_id": "00000000-0000-0000-0000-000000000002",
                    "kind": "adjustment",
                    "direction": "credit",
                    "amount": "5.00000000"
                  },
                  "op": "c"
                }
                """;

        LedgerEvent event = parser.parse(json).orElseThrow();

        assertThat(event.seq()).isEqualTo(7);
        assertThat(event.adjustment()).isTrue();
        assertThat(event.signedAmount()).isEqualByComparingTo(new BigDecimal("5.00000000"));
    }

    @Test
    void ignoresDeleteEvents() {
        assertThat(parser.parse("{\"before\":{}, \"after\":null, \"op\":\"d\"}")).isEmpty();
    }
}
