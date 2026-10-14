package app.maltese.hyperllm.domain.shared;

import org.junit.jupiter.api.Test;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class JsonObjectTest {

    @Test
    void keepsNestedValuesImmutable() {
        Map<String, Object> nested = new LinkedHashMap<>();
        nested.put("streaming", true);
        nested.put("missing", null);
        Map<String, Object> source = new LinkedHashMap<>();
        source.put("capabilities", nested);
        source.put("formats", List.of("text", "image"));

        JsonObject json = JsonObject.of(source);
        source.put("new-key", "ignored");

        assertThat(json.values()).doesNotContainKey("new-key");
        assertThatThrownBy(() -> json.values().put("x", 1))
                .isInstanceOf(UnsupportedOperationException.class);

        @SuppressWarnings("unchecked")
        Map<String, Object> capabilities = (Map<String, Object>) json.values().get("capabilities");
        assertThat(capabilities)
                .containsEntry("streaming", true)
                .containsEntry("missing", null);
    }

    @Test
    void rejectsNonJsonValues() {
        assertThatThrownBy(() -> JsonObject.of(Map.of("bad", new Object())))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void equalityIsBasedOnValues() {
        assertThat(JsonObject.of(Map.of("a", 1)))
                .isEqualTo(JsonObject.of(Map.of("a", 1)));
    }
}
