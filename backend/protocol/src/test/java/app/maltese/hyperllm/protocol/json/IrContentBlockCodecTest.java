package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrMediaSource;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class IrContentBlockCodecTest {

    @Test
    void roundTripsAllContentBlockTypes() {
        List<IrContentBlock> blocks = List.of(
                new IrContentBlock.TextBlock("hello"),
                new IrContentBlock.ImageBlock(
                        new IrMediaSource.Base64("image/png", "aGVsbG8="), "high"),
                new IrContentBlock.FileBlock(
                        new IrMediaSource.FileId("file-1"), "notes.txt"),
                new IrContentBlock.ToolCallBlock(
                        "call-1", "lookup", JsonSupport.parse("{\"q\":\"x\"}")),
                new IrContentBlock.ToolResultBlock(
                        "call-1",
                        List.of(new IrContentBlock.TextBlock("result")),
                        true),
                new IrContentBlock.ThinkingBlock("thinking", "sig"),
                new IrContentBlock.RefusalBlock("cannot comply")
        );

        JsonNode encoded = IrContentBlockCodec.writeArray(blocks);
        List<IrContentBlock> decoded = IrContentBlockCodec.readArray(encoded, "content");

        assertThat(decoded).containsExactlyElementsOf(blocks);
    }

    @Test
    void rejectsUnknownBlockFields() {
        JsonNode node = JsonSupport.parse("""
                {"type":"text","text":"hi","extra":true}
                """);

        assertThatThrownBy(() -> IrContentBlockCodec.read(node))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("unknown field 'extra'");
    }

    @Test
    void rejectsUnknownBlockType() {
        JsonNode node = JsonSupport.parse("""
                {"type":"audio","data":"x"}
                """);

        assertThatThrownBy(() -> IrContentBlockCodec.read(node))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("unknown content block type");
    }

    @Test
    void rejectsUnknownSourceFields() {
        JsonNode node = JsonSupport.parse("""
                {"type":"image","source":{"type":"url","url":"https://example.test/a.png","extra":1}}
                """);

        assertThatThrownBy(() -> IrContentBlockCodec.read(node))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("unknown field 'extra'");
    }

    @Test
    void rejectsFileIdSourceOnImage() {
        JsonNode node = JsonSupport.parse("""
                {"type":"image","source":{"type":"file_id","file_id":"file-1"}}
                """);

        assertThatThrownBy(() -> IrContentBlockCodec.read(node))
                .isInstanceOf(ProtocolException.class)
                .hasMessageContaining("file_id");
    }

    @Test
    void rejectsNestedToolCallInsideToolResult() {
        assertThatThrownBy(() -> new IrContentBlock.ToolResultBlock(
                "call-1",
                List.of(new IrContentBlock.ToolCallBlock(
                        "call-2", "lookup", JsonSupport.parse("{}"))),
                false))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("tool_result");
    }
}
