package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import tools.jackson.databind.JsonNode;

import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Set;

/**
 * Strict JSON field accessors.
 *
 * <p>Unknown fields are rejected rather than ignored. Optional fields treat an
 * explicit JSON {@code null} as invalid; callers should omit the field when it
 * is not provided.</p>
 */
public final class JsonFields {

    public static final String VENDOR_EXTENSIONS = "vendor_extensions";

    private JsonFields() {
    }

    public static JsonNode requireObject(JsonNode node, String context) {
        if (node == null || !node.isObject()) {
            throw ProtocolException.invalidRequest(context + " must be a JSON object");
        }
        return node;
    }

    public static void requireOnly(JsonNode node, String context, Set<String> allowedFields) {
        requireObject(node, context);
        for (String field : node.propertyNames()) {
            if (!allowedFields.contains(field)) {
                throw ProtocolException.invalidRequest(
                        context + " contains unknown field '" + field + "'");
            }
        }
    }

    /**
     * Strict field whitelist with an explicit vendor-extension allowlist.
     *
     * <p>Extensions are only accepted under {@code vendor_extensions} and only
     * for namespaced keys listed by the caller. An empty allowlist rejects the
     * container entirely.</p>
     */
    public static void requireOnly(
            JsonNode node,
            String context,
            Set<String> allowedFields,
            Set<String> allowedExtensions
    ) {
        requireObject(node, context);
        for (String field : node.propertyNames()) {
            if (allowedFields.contains(field)) {
                continue;
            }
            if (!VENDOR_EXTENSIONS.equals(field)) {
                throw ProtocolException.invalidRequest(
                        context + " contains unknown field '" + field + "'");
            }
            JsonNode extensions = node.get(field);
            if (extensions == null || !extensions.isObject()) {
                throw ProtocolException.invalidRequest(
                        context + " field 'vendor_extensions' must be an object");
            }
            for (String extension : extensions.propertyNames()) {
                if (!allowedExtensions.contains(extension)) {
                    throw ProtocolException.invalidRequest(
                            context + " contains unknown vendor extension '"
                                    + extension + "'");
                }
            }
        }
    }

    public static JsonNode requireField(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null || value.isNull()) {
            throw ProtocolException.invalidRequest(
                    context + " requires field '" + field + "'");
        }
        return value;
    }

    public static String requireString(JsonNode node, String field, String context) {
        JsonNode value = requireField(node, field, context);
        if (!value.isString()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a string");
        }
        return value.asString();
    }

    public static String optionalString(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null) {
            return null;
        }
        if (value.isNull() || !value.isString()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a string");
        }
        return value.asString();
    }

    public static int requireInt(JsonNode node, String field, String context) {
        JsonNode value = requireField(node, field, context);
        if (!value.isIntegralNumber()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an integer");
        }
        return value.asInt();
    }

    public static boolean requireBoolean(JsonNode node, String field, String context) {
        JsonNode value = requireField(node, field, context);
        if (!value.isBoolean()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a boolean");
        }
        return value.asBoolean();
    }

    public static Integer optionalInt(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null) {
            return null;
        }
        if (value.isNull() || !value.isIntegralNumber()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an integer");
        }
        return value.asInt();
    }

    public static Double optionalDouble(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null) {
            return null;
        }
        if (value.isNull() || !value.isNumber()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a number");
        }
        return value.asDouble();
    }

    public static Boolean optionalBoolean(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null) {
            return null;
        }
        if (value.isNull() || !value.isBoolean()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a boolean");
        }
        return value.asBoolean();
    }

    public static JsonNode requireArray(JsonNode node, String field, String context) {
        JsonNode value = requireField(node, field, context);
        if (!value.isArray()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an array");
        }
        return value;
    }

    public static List<String> stringList(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null) {
            return List.of();
        }
        if (value.isNull() || !value.isArray()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be an array of strings");
        }
        List<String> result = new ArrayList<>();
        for (JsonNode item : value) {
            if (!item.isString()) {
                throw ProtocolException.invalidRequest(
                        context + " field '" + field + "' must be an array of strings");
            }
            result.add(item.asString());
        }
        return List.copyOf(result);
    }

    public static void requireFieldNames(
            JsonNode node,
            String context,
            Collection<String> requiredFields
    ) {
        for (String field : requiredFields) {
            requireField(node, field, context);
        }
    }
}
