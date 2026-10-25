package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrTool;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;
import app.maltese.hyperllm.protocol.json.JsonSupport;

import java.util.List;

/**
 * Rough token estimator used only when an upstream omits usage.
 *
 * <p>The estimate is deliberately simple and is always marked
 * {@code source=estimated}; it must not be reported as upstream usage.</p>
 */
public final class UsageEstimator {

    private UsageEstimator() {
    }

    public static IrUsage estimate(IrRequest request, IrResponse response) {
        int inputCharacters = 0;
        int outputCharacters = 0;
        if (request != null) {
            inputCharacters += estimateMessages(request.messages());
            if (request.instructions() != null) {
                inputCharacters += request.instructions().length();
            }
            inputCharacters += estimateTools(request.tools());
        }
        if (response != null) {
            outputCharacters = estimateBlocks(response.content());
        }
        return new IrUsage(
                tokens(inputCharacters),
                tokens(outputCharacters),
                0,
                0,
                0,
                UsageSource.ESTIMATED);
    }

    public static int estimateBlocks(List<IrContentBlock> blocks) {
        int characters = 0;
        for (IrContentBlock block : blocks) {
            switch (block) {
                case IrContentBlock.TextBlock text -> characters += text.text().length();
                case IrContentBlock.ImageBlock image -> characters += 256;
                case IrContentBlock.FileBlock file ->
                        characters += file.filename() == null ? 256 : file.filename().length();
                case IrContentBlock.ToolCallBlock toolCall ->
                        characters += toolCall.name().length()
                                + JsonSupport.write(toolCall.arguments()).length();
                case IrContentBlock.ToolResultBlock toolResult ->
                        characters += estimateBlocks(toolResult.content());
                case IrContentBlock.ThinkingBlock thinking ->
                        characters += thinking.thinking().length();
                case IrContentBlock.RefusalBlock refusal ->
                        characters += refusal.refusal().length();
            }
        }
        return characters;
    }

    private static int estimateMessages(List<IrMessage> messages) {
        int characters = 0;
        for (IrMessage message : messages) {
            characters += message.role().name().length();
            characters += estimateBlocks(message.content());
        }
        return characters;
    }

    private static int estimateTools(List<IrTool> tools) {
        int characters = 0;
        for (IrTool tool : tools) {
            characters += tool.name().length();
            if (tool.description() != null) {
                characters += tool.description().length();
            }
            characters += JsonSupport.write(tool.inputSchema()).length();
        }
        return characters;
    }

    private static int tokens(int characters) {
        return characters == 0 ? 0 : Math.max(1, characters / 4);
    }
}
