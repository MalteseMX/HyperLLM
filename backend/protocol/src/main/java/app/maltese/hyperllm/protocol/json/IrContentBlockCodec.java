package app.maltese.hyperllm.protocol.json;

import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrThinkingReplay;
import app.maltese.hyperllm.protocol.ir.IrMediaSource;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

import java.util.ArrayList;
import java.util.List;
import java.util.Set;

/**
 * Strict codec for the canonical IR content-block JSON representation.
 *
 * <p>Protocol adapters may map wire data directly to IR records, but any
 * canonical JSON ingress or fixture must pass through this codec so unknown
 * fields and unsupported block types are rejected consistently.</p>
 */
public final class IrContentBlockCodec {

    private static final Set<String> TEXT_FIELDS = Set.of("type", "text");
    private static final Set<String> IMAGE_FIELDS = Set.of("type", "source", "detail");
    private static final Set<String> FILE_FIELDS = Set.of("type", "source", "filename");
    private static final Set<String> TOOL_CALL_FIELDS =
            Set.of("type", "id", "name", "arguments");
    private static final Set<String> TOOL_RESULT_FIELDS =
            Set.of("type", "tool_call_id", "content", "is_error");
    private static final Set<String> THINKING_FIELDS =
            Set.of("type", "thinking", "signature", "replay");
    private static final Set<String> REFUSAL_FIELDS = Set.of("type", "refusal");

    private static final Set<String> SOURCE_BASE64_FIELDS =
            Set.of("type", "media_type", "data");
    private static final Set<String> SOURCE_URL_FIELDS =
            Set.of("type", "url", "media_type");
    private static final Set<String> SOURCE_FILE_ID_FIELDS =
            Set.of("type", "file_id");

    private IrContentBlockCodec() {
    }

    public static IrContentBlock read(JsonNode node) {
        JsonFields.requireObject(node, "content block");
        String type = JsonFields.requireString(node, "type", "content block");

        return switch (type) {
            case "text" -> {
                JsonFields.requireOnly(node, "text block", TEXT_FIELDS);
                yield new IrContentBlock.TextBlock(
                        JsonFields.requireString(node, "text", "text block"));
            }
            case "image" -> {
                JsonFields.requireOnly(node, "image block", IMAGE_FIELDS);
                yield new IrContentBlock.ImageBlock(
                        readSource(JsonFields.requireField(node, "source", "image block"),
                                "image block", false),
                        JsonFields.optionalString(node, "detail", "image block"));
            }
            case "file" -> {
                JsonFields.requireOnly(node, "file block", FILE_FIELDS);
                yield new IrContentBlock.FileBlock(
                        readSource(JsonFields.requireField(node, "source", "file block"),
                                "file block", true),
                        JsonFields.optionalString(node, "filename", "file block"));
            }
            case "tool_call" -> {
                JsonFields.requireOnly(node, "tool_call block", TOOL_CALL_FIELDS);
                JsonNode arguments = JsonFields.requireField(node, "arguments", "tool_call block");
                if (!arguments.isObject()) {
                    throw ProtocolException.invalidRequest(
                            "tool_call block field 'arguments' must be an object");
                }
                yield new IrContentBlock.ToolCallBlock(
                        JsonFields.requireString(node, "id", "tool_call block"),
                        JsonFields.requireString(node, "name", "tool_call block"),
                        arguments);
            }
            case "tool_result" -> {
                JsonFields.requireOnly(node, "tool_result block", TOOL_RESULT_FIELDS);
                yield new IrContentBlock.ToolResultBlock(
                        JsonFields.requireString(node, "tool_call_id", "tool_result block"),
                        readArray(JsonFields.requireField(node, "content", "tool_result block"),
                                "tool_result content"),
                        Boolean.TRUE.equals(JsonFields.optionalBoolean(
                                node, "is_error", "tool_result block")));
            }
            case "thinking" -> {
                JsonFields.requireOnly(node, "thinking block", THINKING_FIELDS);
                yield new IrContentBlock.ThinkingBlock(
                        JsonFields.requireString(node, "thinking", "thinking block"),
                        readThinkingReplay(node));
            }
            case "refusal" -> {
                JsonFields.requireOnly(node, "refusal block", REFUSAL_FIELDS);
                yield new IrContentBlock.RefusalBlock(
                        JsonFields.requireString(node, "refusal", "refusal block"));
            }
            default -> throw ProtocolException.invalidRequest(
                    "unknown content block type '" + type + "'");
        };
    }

    public static List<IrContentBlock> readArray(JsonNode node, String context) {
        if (node == null || !node.isArray()) {
            throw ProtocolException.invalidRequest(context + " must be an array");
        }
        List<IrContentBlock> blocks = new ArrayList<>();
        int index = 0;
        for (JsonNode item : node) {
            try {
                blocks.add(read(item));
            } catch (ProtocolException e) {
                throw ProtocolException.invalidRequest(
                        context + "[" + index + "]: " + e.error().message(), e);
            }
            index++;
        }
        return List.copyOf(blocks);
    }

    public static JsonNode write(IrContentBlock block) {
        if (block == null) {
            throw new IllegalArgumentException("block must not be null");
        }
        ObjectNode node = JsonSupport.objectNode();
        switch (block) {
            case IrContentBlock.TextBlock text -> {
                node.put("type", "text");
                node.put("text", text.text());
            }
            case IrContentBlock.ImageBlock image -> {
                node.put("type", "image");
                node.set("source", writeSource(image.source()));
                if (image.detail() != null) {
                    node.put("detail", image.detail());
                }
            }
            case IrContentBlock.FileBlock file -> {
                node.put("type", "file");
                node.set("source", writeSource(file.source()));
                if (file.filename() != null) {
                    node.put("filename", file.filename());
                }
            }
            case IrContentBlock.ToolCallBlock toolCall -> {
                node.put("type", "tool_call");
                node.put("id", toolCall.id());
                node.put("name", toolCall.name());
                node.set("arguments", toolCall.arguments());
            }
            case IrContentBlock.ToolResultBlock toolResult -> {
                node.put("type", "tool_result");
                node.put("tool_call_id", toolResult.toolCallId());
                node.set("content", writeArray(toolResult.content()));
                if (toolResult.error()) {
                    node.put("is_error", true);
                }
            }
            case IrContentBlock.ThinkingBlock thinking -> {
                node.put("type", "thinking");
                node.put("thinking", thinking.thinking());
                if (thinking.replay() != null) {
                    node.set("replay", writeThinkingReplay(thinking.replay()));
                }
            }
            case IrContentBlock.RefusalBlock refusal -> {
                node.put("type", "refusal");
                node.put("refusal", refusal.refusal());
            }
        }
        return node;
    }

    public static ArrayNode writeArray(List<IrContentBlock> blocks) {
        ArrayNode array = JsonSupport.arrayNode();
        for (IrContentBlock block : blocks) {
            array.add(write(block));
        }
        return array;
    }

    private static IrThinkingReplay readThinkingReplay(JsonNode block) {
        if (!block.has("replay")) {
            String signature = JsonFields.optionalString(block, "signature", "thinking block");
            return signature == null ? null : new IrThinkingReplay.Anthropic(signature);
        }
        if (block.has("signature")) {
            throw ProtocolException.invalidRequest("thinking signature and replay cannot both be set");
        }
        JsonNode node = block.get("replay");
        String source = JsonFields.requireString(node, "source", "thinking replay");
        return switch (source) {
            case "anthropic" -> {
                JsonFields.requireOnly(node, "thinking replay", Set.of("source", "signature"));
                yield new IrThinkingReplay.Anthropic(
                        JsonFields.optionalString(node, "signature", "thinking replay"));
            }
            case "openai_responses" -> {
                JsonFields.requireOnly(node, "thinking replay", Set.of(
                        "source", "id", "summary", "content", "encrypted_content", "status"));
                yield new IrThinkingReplay.OpenAiResponses(
                        JsonFields.requireString(node, "id", "thinking replay"),
                        readReplayText(node, "summary"),
                        node.has("content") ? readReplayText(node, "content") : null,
                        JsonFields.optionalString(node, "encrypted_content", "thinking replay"),
                        JsonFields.optionalString(node, "status", "thinking replay"));
            }
            default -> throw ProtocolException.invalidRequest("unknown thinking replay source " + source);
        };
    }

    private static List<String> readReplayText(JsonNode node, String field) {
        List<String> text = new ArrayList<>();
        for (JsonNode part : JsonFields.requireArray(node, field, "thinking replay")) {
            if (!part.isString()) {
                throw ProtocolException.invalidRequest("thinking replay " + field + " must contain strings");
            }
            text.add(part.asString());
        }
        return List.copyOf(text);
    }

    private static ObjectNode writeThinkingReplay(IrThinkingReplay replay) {
        ObjectNode node = JsonSupport.objectNode();
        switch (replay) {
            case IrThinkingReplay.Anthropic anthropic -> {
                node.put("source", "anthropic");
                if (anthropic.signature() != null) {
                    node.put("signature", anthropic.signature());
                }
            }
            case IrThinkingReplay.OpenAiResponses responses -> {
                node.put("source", "openai_responses");
                node.put("id", responses.id());
                responses.summary().forEach(node.putArray("summary")::add);
                if (responses.content() != null) {
                    responses.content().forEach(node.putArray("content")::add);
                }
                if (responses.encryptedContent() != null) {
                    node.put("encrypted_content", responses.encryptedContent());
                }
                if (responses.status() != null) {
                    node.put("status", responses.status());
                }
            }
        }
        return node;
    }

    private static IrMediaSource readSource(
            JsonNode node,
            String context,
            boolean allowFileId
    ) {
        JsonFields.requireObject(node, context + " source");
        String type = JsonFields.requireString(node, "type", context + " source");
        return switch (type) {
            case "base64" -> {
                JsonFields.requireOnly(node, context + " base64 source", SOURCE_BASE64_FIELDS);
                yield new IrMediaSource.Base64(
                        JsonFields.requireString(node, "media_type", context + " base64 source"),
                        JsonFields.requireString(node, "data", context + " base64 source"));
            }
            case "url" -> {
                JsonFields.requireOnly(node, context + " url source", SOURCE_URL_FIELDS);
                yield new IrMediaSource.Url(
                        JsonFields.optionalString(node, "media_type", context + " url source"),
                        JsonFields.requireString(node, "url", context + " url source"));
            }
            case "file_id" -> {
                if (!allowFileId) {
                    throw ProtocolException.invalidRequest(
                            context + " does not support file_id sources");
                }
                JsonFields.requireOnly(node, context + " file_id source", SOURCE_FILE_ID_FIELDS);
                yield new IrMediaSource.FileId(
                        JsonFields.requireString(node, "file_id", context + " file_id source"));
            }
            default -> throw ProtocolException.invalidRequest(
                    context + " has unknown source type '" + type + "'");
        };
    }

    private static JsonNode writeSource(IrMediaSource source) {
        ObjectNode node = JsonSupport.objectNode();
        switch (source) {
            case IrMediaSource.Base64 base64 -> {
                node.put("type", "base64");
                node.put("media_type", base64.mediaType());
                node.put("data", base64.data());
            }
            case IrMediaSource.Url url -> {
                node.put("type", "url");
                if (url.mediaType() != null) {
                    node.put("media_type", url.mediaType());
                }
                node.put("url", url.url());
            }
            case IrMediaSource.FileId fileId -> {
                node.put("type", "file_id");
                node.put("file_id", fileId.fileId());
            }
        }
        return node;
    }
}
