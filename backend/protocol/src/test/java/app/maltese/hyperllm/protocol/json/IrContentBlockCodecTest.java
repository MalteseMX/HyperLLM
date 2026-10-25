package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrThinkingReplay;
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
                new IrContentBlock.ThinkingBlock("thinking", new IrThinkingReplay.Anthropic("sig")),
                IrContentBlock.ThinkingBlock.responses(new IrThinkingReplay.OpenAiResponses(
                        "rs_1", List.of("one", "two"), List.of("raw"), "encrypted", "completed")),
                IrContentBlock.ThinkingBlock.responses(new IrThinkingReplay.OpenAiResponses(
                        "rs_2", List.of(), null, "encrypted-only", null)),
                new IrContentBlock.RefusalBlock("cannot comply")
        );

        JsonNode encoded = IrContentBlockCodec.writeArray(blocks);
        List<IrContentBlock> decoded = IrContentBlockCodec.readArray(encoded, "content");

        assertThat(decoded).containsExactlyElementsOf(blocks);
    }

    @Test
    void readsLegacySignatureAsAnthropicOnly() {
        var block = IrContentBlockCodec.read(JsonSupport.parse("""
                {"type":"thinking","thinking":"thought","signature":"sig"}
                """));
        assertThat(block).isEqualTo(new IrContentBlock.ThinkingBlock(
                "thought", new IrThinkingReplay.Anthropic("sig")));
        assertThat(IrContentBlockCodec.write(block).has("signature")).isFalse();
        assertThatThrownBy(() -> IrContentBlockCodec.read(JsonSupport.parse("""
                {"type":"thinking","thinking":"thought","signature":"sig",
                 "replay":{"source":"anthropic","signature":"sig"}}
                """))).isInstanceOf(ProtocolException.class);
    }

    @Test
    void rejectsUnknownReplaySourceAndInconsistentText() {
        assertThatThrownBy(() -> IrContentBlockCodec.read(JsonSupport.parse("""
                {"type":"thinking","thinking":"thought","replay":{"source":"other"}}
                """))).isInstanceOf(ProtocolException.class);
        assertThatThrownBy(() -> new IrContentBlock.ThinkingBlock("different",
                new IrThinkingReplay.OpenAiResponses("rs_1", List.of("summary"), null, null, null)))
                .isInstanceOf(IllegalArgumentException.class);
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
