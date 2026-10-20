package app.maltese.hyperllm.worker.billing;

import app.maltese.hyperllm.domain.billing.LedgerDirection;
import app.maltese.hyperllm.domain.billing.LedgerKind;
import app.maltese.hyperllm.domain.shared.WireEnums;
import org.springframework.stereotype.Service;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

import java.math.BigDecimal;
import java.util.Optional;
import java.util.UUID;

@Service
public class DebeziumLedgerEventParser {

    private final ObjectMapper objectMapper;

    public DebeziumLedgerEventParser(ObjectMapper objectMapper) {
        this.objectMapper = objectMapper;
    }

    public Optional<LedgerEvent> parse(String payload) {
        JsonNode root = objectMapper.readTree(payload);
        JsonNode after = root.has("after") ? root.get("after") : root;
        if (after == null || after.isNull()) {
            return Optional.empty();
        }
        return Optional.of(new LedgerEvent(
                after.get("seq").asLong(),
                UUID.fromString(after.get("wallet_id").asString()),
                UUID.fromString(after.get("workspace_id").asString()),
                WireEnums.fromWire(LedgerKind.class,
                        text(after, "kind", LedgerKind.REQUEST.wireValue())),
                WireEnums.fromWire(LedgerDirection.class,
                        text(after, "direction", LedgerDirection.DEBIT.wireValue())),
                decimal(after.get("amount"))));
    }

    private static String text(JsonNode node, String field, String fallback) {
        JsonNode value = node.get(field);
        return value == null || value.isNull() ? fallback : value.asString();
    }

    private static BigDecimal decimal(JsonNode node) {
        if (node == null || node.isNull()) {
            return BigDecimal.ZERO;
        }
        return node.isNumber() ? node.decimalValue() : new BigDecimal(node.asString());
    }
}
