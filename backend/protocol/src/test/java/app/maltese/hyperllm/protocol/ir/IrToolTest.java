package app.maltese.hyperllm.protocol.ir;

import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class IrToolTest {

    @Test
    void requiresNameAndObjectSchema() {
        IrTool tool = new IrTool(
                "lookup",
                "Look up a record",
                JsonSupport.parse("{\"type\":\"object\"}"),
                true);

        assertThat(tool.name()).isEqualTo("lookup");
        assertThat(tool.strict()).isTrue();

        assertThatThrownBy(() -> new IrTool(
                " ", "desc", JsonSupport.parse("{}"), null))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("name");

        assertThatThrownBy(() -> new IrTool(
                "lookup", "desc", JsonSupport.parse("[]"), null))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("inputSchema");
    }

    @Test
    void toolChoiceRequiresToolsWhenNotAuto() {
        assertThatThrownBy(() -> new IrRequest(
                "m", List.of(),
                false, false, null, null, null, List.of(),
                List.of(), IrToolChoice.required(), null))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("toolChoice");
    }
}
