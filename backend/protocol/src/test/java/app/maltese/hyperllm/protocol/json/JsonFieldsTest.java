package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

import java.util.List;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class JsonFieldsTest {

    @Test
    void rejectsUnknownFields() {
        JsonNode node = JsonSupport.parse("{\"model\":\"m\",\"extra\":1}");

        assertThatThrownBy(() -> JsonFields.requireOnly(node, "request", Set.of("model")))
                .isInstanceOfSatisfying(ProtocolException.class, e -> {
                    assertThat(e.error().type()).isEqualTo(IrErrorType.INVALID_REQUEST);
                    assertThat(e.error().message()).contains("unknown field 'extra'");
                });
    }

    @Test
    void optionalFieldsTreatExplicitNullAsInvalid() {
        JsonNode node = JsonSupport.parse("{\"maybe\":null}");

        assertThatThrownBy(() -> JsonFields.optionalString(node, "maybe", "request"))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("maybe");
    }

    @Test
    void optionalFieldsReturnNullWhenAbsent() {
        JsonNode node = JsonSupport.parse("{}");

        assertThat(JsonFields.optionalString(node, "maybe", "request")).isNull();
        assertThat(JsonFields.optionalInt(node, "count", "request")).isNull();
        assertThat(JsonFields.optionalBoolean(node, "flag", "request")).isNull();
    }

    @Test
    void rejectsWrongTypes() {
        JsonNode node = JsonSupport.parse("{\"count\":\"one\"}");

        assertThatThrownBy(() -> JsonFields.optionalInt(node, "count", "request"))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("integer");
    }

    @Test
    void readsStringLists() {
        JsonNode node = JsonSupport.parse("{\"stop\":[\"a\",\"b\"]}");

        assertThat(JsonFields.stringList(node, "stop", "request"))
                .containsExactly("a", "b");
    }

    @Test
    void rejectsNonObjectNodes() {
        JsonNode node = JsonSupport.parse("[]");

        assertThatThrownBy(() -> JsonFields.requireObject(node, "request"))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("JSON object");
    }

    @Test
    void parsesJsonAndWritesItBack() {
        JsonNode node = JsonSupport.parse("{\"a\":1}");

        assertThat(JsonFields.optionalInt(node, "a", "test")).isEqualTo(1);
        assertThat(JsonSupport.write(node)).isEqualTo("{\"a\":1}");
    }

    @Test
    void acceptsOnlyExplicitVendorExtensions() {
        JsonNode node = JsonSupport.parse("""
                {"model":"m","vendor_extensions":{"acme.trace":"x"}}
                """);

        JsonFields.requireOnly(node, "request", Set.of("model"), Set.of("acme.trace"));
    }

    @Test
    void rejectsUnlistedVendorExtensions() {
        JsonNode node = JsonSupport.parse("""
                {"model":"m","vendor_extensions":{"acme.trace":"x"}}
                """);

        assertThatThrownBy(() -> JsonFields.requireOnly(
                node, "request", Set.of("model"), Set.of("other.extension")))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("unknown vendor extension 'acme.trace'");
    }

    @Test
    void rejectsVendorExtensionsByDefault() {
        JsonNode node = JsonSupport.parse("""
                {"model":"m","vendor_extensions":{"acme.trace":"x"}}
                """);

        assertThatThrownBy(() -> JsonFields.requireOnly(node, "request", Set.of("model")))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("unknown field 'vendor_extensions'");
    }
}
