package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import tools.jackson.core.JacksonException;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.JsonNodeFactory;
import tools.jackson.databind.node.ObjectNode;

/**
 * Shared Jackson 3 entry points.
 */
public final class JsonSupport {

    private static final JsonMapper MAPPER = JsonMapper.builder().build();

    private JsonSupport() {
    }

    public static JsonNode parse(String json) {
        if (json == null || json.isBlank()) {
            throw ProtocolException.invalidRequest("JSON body must not be empty");
        }
        try {
            JsonNode node = MAPPER.readTree(json);
            if (node == null) {
                throw ProtocolException.invalidRequest("JSON body must not be empty");
            }
            return node;
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public static JsonNode parse(byte[] json) {
        if (json == null || json.length == 0) {
            throw ProtocolException.invalidRequest("JSON body must not be empty");
        }
        try {
            JsonNode node = MAPPER.readTree(json);
            if (node == null) {
                throw ProtocolException.invalidRequest("JSON body must not be empty");
            }
            return node;
        } catch (JacksonException e) {
            throw ProtocolException.invalidRequest("invalid JSON: " + e.getMessage(), e);
        }
    }

    public static String write(JsonNode node) {
        if (node == null) {
            throw ProtocolException.invalidRequest("JSON node must not be null");
        }
        try {
            return MAPPER.writeValueAsString(node);
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to write JSON", e);
        }
    }

    public static byte[] writeBytes(JsonNode node) {
        if (node == null) {
            throw ProtocolException.invalidRequest("JSON node must not be null");
        }
        try {
            return MAPPER.writeValueAsBytes(node);
        } catch (JacksonException e) {
            throw ProtocolException.internal("failed to write JSON", e);
        }
    }

    public static ObjectNode objectNode() {
        return JsonNodeFactory.instance.objectNode();
    }

    public static ArrayNode arrayNode() {
        return JsonNodeFactory.instance.arrayNode();
    }

    public static JsonMapper mapper() {
        return MAPPER;
    }
}
