package app.maltese.hyperllm.protocol.adapter.openai;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamReader;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamWriter;
import app.maltese.hyperllm.protocol.adapter.StreamWriteContext;
import app.maltese.hyperllm.protocol.capability.CapabilityRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrMediaSource;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrStreamEvent;
import app.maltese.hyperllm.protocol.ir.IrTool;
import app.maltese.hyperllm.protocol.ir.IrToolChoice;
import app.maltese.hyperllm.protocol.ir.IrUsage;
import app.maltese.hyperllm.protocol.ir.UsageSource;
import app.maltese.hyperllm.protocol.json.JsonFields;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import app.maltese.hyperllm.protocol.json.JsonText;
import app.maltese.hyperllm.protocol.json.Utf8JsonCursor;
import app.maltese.hyperllm.protocol.sse.SseFrameWriter;
import tools.jackson.core.JsonGenerator;
import tools.jackson.core.JsonToken;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

import java.io.OutputStream;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Consumer;

import static app.maltese.hyperllm.protocol.ir.IrContentType.REFUSAL;
import static app.maltese.hyperllm.protocol.ir.IrContentType.TEXT;
import static app.maltese.hyperllm.protocol.ir.IrContentType.TOOL_CALL;

/**
 * OpenAI Chat Completions reader/writer.
 */
public final class OpenAiChatAdapter implements ProtocolAdapter {

    private static final Set<String> REQUEST_FIELDS = Set.of(
            "model", "messages", "temperature", "top_p", "max_tokens",
            "max_completion_tokens", "stop", "stream", "stream_options",
            "tools", "tool_choice", "parallel_tool_calls");
    private static final Set<String> MESSAGE_FIELDS = Set.of(
            "role", "content", "tool_calls", "tool_call_id", "refusal");
    private static final Set<String> TEXT_PART_FIELDS = Set.of("type", "text");
    private static final Set<String> IMAGE_PART_FIELDS = Set.of("type", "image_url");
    private static final Set<String> IMAGE_URL_FIELDS = Set.of("url", "detail");
    private static final Set<String> FILE_PART_FIELDS = Set.of("type", "file");
    private static final Set<String> FILE_FIELDS = Set.of("file_id", "filename");
    private static final Set<String> TOOL_CALL_FIELDS =
            Set.of("id", "type", "function");
    private static final Set<String> TOOL_CALL_FUNCTION_FIELDS =
            Set.of("name", "arguments");
    private static final Set<String> TOOL_FIELDS = Set.of("type", "function");
    private static final Set<String> TOOL_FUNCTION_FIELDS =
            Set.of("name", "description", "parameters", "strict");
    private static final Set<String> TOOL_CHOICE_OBJECT_FIELDS = Set.of("type", "function");
    private static final Set<String> TOOL_CHOICE_FUNCTION_FIELDS = Set.of("name");
    private static final Set<String> STREAM_OPTIONS_FIELDS = Set.of("include_usage");
    private static final Set<String> USAGE_FIELDS = Set.of(
            "prompt_tokens", "completion_tokens", "total_tokens",
            "prompt_tokens_details", "completion_tokens_details");
    private static final Set<String> PROMPT_DETAILS_FIELDS = Set.of("cached_tokens");
    private static final Set<String> COMPLETION_DETAILS_FIELDS = Set.of("reasoning_tokens");
    private static final Set<String> RESPONSE_FIELDS = Set.of(
            "id", "object", "created", "model", "choices", "usage",
            "system_fingerprint");
    private static final Set<String> CHOICE_FIELDS =
            Set.of("index", "message", "finish_reason", "logprobs");
    private static final Set<String> RESPONSE_MESSAGE_FIELDS =
            Set.of("role", "content", "tool_calls", "refusal");
    private static final Set<String> ERROR_ENVELOPE_FIELDS = Set.of("error");
    private static final Set<String> ERROR_FIELDS = Set.of("message", "type", "param", "code");

    private static final Set<String> CHUNK_FIELDS = Set.of(
            "id", "object", "created", "model", "choices", "usage",
            "system_fingerprint");
    private static final Set<String> CHUNK_CHOICE_FIELDS =
            Set.of("index", "delta", "finish_reason", "logprobs");
    private static final Set<String> DELTA_FIELDS =
            Set.of("role", "content", "tool_calls", "refusal");
    private static final Set<String> DELTA_TOOL_CALL_FIELDS =
            Set.of("index", "id", "type", "function");
    private static final Set<String> DELTA_TOOL_FUNCTION_FIELDS =
            Set.of("name", "arguments");

    private final CapabilityRegistry capabilities;

    public OpenAiChatAdapter() {
        this(CapabilityRegistry.defaults());
    }

    public OpenAiChatAdapter(CapabilityRegistry capabilities) {
        if (capabilities == null) {
            throw new IllegalArgumentException("capabilities must not be null");
        }
        this.capabilities = capabilities;
    }

    @Override
    public Protocol protocol() {
        return Protocol.OPENAI_CHAT;
    }

    private static final int PART_BIT_TYPE = 1 << 0;
    private static final int PART_BIT_TEXT = 1 << 1;
    private static final int PART_BIT_IMAGE_URL = 1 << 2;
    private static final int PART_BIT_FILE = 1 << 3;

    private static final int PART_MASK_TEXT = PART_BIT_TYPE | PART_BIT_TEXT;
    private static final int PART_MASK_IMAGE_URL = PART_BIT_TYPE | PART_BIT_IMAGE_URL;
    private static final int PART_MASK_FILE = PART_BIT_TYPE | PART_BIT_FILE;

    @Override
    public IrRequest readRequest(byte[] utf8Body) {
        try (Utf8JsonCursor cursor = new Utf8JsonCursor(utf8Body)) {
            if (cursor.nextToken() == null) {
                throw ProtocolException.invalidRequest("JSON body must not be empty");
            }
            cursor.requireObject("chat request");

            String model = null;
            List<IrMessage> messages = null;
            Double temperature = null;
            Double topP = null;
            Integer maxTokens = null;
            Integer maxCompletionTokens = null;
            List<String> stop = List.of();
            boolean stream = false;
            boolean includeUsage = false;
            JsonNode toolsNode = null;
            JsonNode toolChoiceNode = null;
            Boolean parallelToolCalls = null;

            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String field = cursor.currentName();
                cursor.nextToken();
                switch (field) {
                    case "model" -> model = cursor.readRequiredString("chat request", "model");
                    case "messages" -> {
                        cursor.requireArray("chat request", "messages");
                        messages = new ArrayList<>();
                        int index = 0;
                        while (cursor.nextToken() != JsonToken.END_ARRAY) {
                            messages.add(readMessage(cursor, "chat message[" + index + "]"));
                            index++;
                        }
                    }
                    case "temperature" -> temperature = cursor.readDouble("chat request", "temperature");
                    case "top_p" -> topP = cursor.readDouble("chat request", "top_p");
                    case "max_tokens" -> maxTokens = cursor.readInt("chat request", "max_tokens");
                    case "max_completion_tokens" -> maxCompletionTokens = cursor.readInt(
                            "chat request", "max_completion_tokens");
                    case "stop" -> stop = readStop(cursor);
                    case "stream" -> stream = cursor.readBoolean("chat request", "stream");
                    case "stream_options" -> includeUsage = readStreamOptions(cursor);
                    case "tools" -> toolsNode = cursor.readTree();
                    case "tool_choice" -> toolChoiceNode = cursor.readTree();
                    case "parallel_tool_calls" -> parallelToolCalls = cursor.readBoolean(
                            "chat request", "parallel_tool_calls");
                    default -> throw ProtocolException.invalidRequest(
                            "chat request contains unknown field '" + field + "'");
                }
            }

            if (model == null) {
                throw ProtocolException.invalidRequest("chat request requires field 'model'");
            }
            if (messages == null) {
                throw ProtocolException.invalidRequest("chat request requires field 'messages'");
            }
            if (messages.isEmpty()) {
                throw ProtocolException.invalidRequest("chat request requires messages");
            }
            if (maxTokens != null && maxCompletionTokens != null) {
                throw ProtocolException.invalidRequest(
                        "chat request cannot contain both max_tokens and max_completion_tokens");
            }
            Integer resolvedMaxTokens = maxTokens != null ? maxTokens : maxCompletionTokens;
            List<IrTool> tools = readTools(toolsNode);
            IrToolChoice toolChoice = readToolChoice(toolChoiceNode, tools);

            return new IrRequest(
                    model,
                    messages,
                    stream,
                    includeUsage,
                    resolvedMaxTokens,
                    temperature,
                    topP,
                    stop,
                    tools,
                    toolChoice,
                    parallelToolCalls);
        }
    }

    @Override
    public IrRequest readRequest(JsonNode wire) {
        JsonFields.requireOnly(wire, "chat request", REQUEST_FIELDS);
        String model = JsonFields.requireString(wire, "model", "chat request");
        JsonNode messageArray = JsonFields.requireArray(wire, "messages", "chat request");
        if (messageArray.size() == 0) {
            throw ProtocolException.invalidRequest("chat request requires messages");
        }
        List<IrMessage> messages = new ArrayList<>();
        for (int i = 0; i < messageArray.size(); i++) {
            messages.add(readMessage(messageArray.get(i), "chat message[" + i + "]"));
        }

        Integer maxTokens = readMaxTokens(wire);
        boolean stream = Boolean.TRUE.equals(
                JsonFields.optionalBoolean(wire, "stream", "chat request"));
        boolean includeUsage = false;
        if (wire.has("stream_options")) {
            JsonNode options = wire.get("stream_options");
            JsonFields.requireOnly(options, "chat stream_options", STREAM_OPTIONS_FIELDS);
            includeUsage = Boolean.TRUE.equals(JsonFields.optionalBoolean(
                    options, "include_usage", "chat stream_options"));
        }
        List<IrTool> tools = readTools(wire.get("tools"));
        IrToolChoice toolChoice = readToolChoice(wire.get("tool_choice"), tools);
        Boolean parallelToolCalls = JsonFields.optionalBoolean(
                wire, "parallel_tool_calls", "chat request");

        return new IrRequest(
                model,
                messages,
                stream,
                includeUsage,
                maxTokens,
                JsonFields.optionalDouble(wire, "temperature", "chat request"),
                JsonFields.optionalDouble(wire, "top_p", "chat request"),
                readStop(wire),
                tools,
                toolChoice,
                parallelToolCalls);
    }

    @Override
    public void writeRequest(IrRequest request, JsonGenerator out) {
        if (!request.state().isEmpty()) {
            throw ProtocolException.invalidRequest(
                    "chat does not support stateful request fields");
        }
        if (request.temperature() != null && request.temperature() > 2) {
            throw ProtocolException.invalidRequest(
                    "chat temperature must be between 0 and 2");
        }
        List<IrMessage> projected = request.messagesWithInstructions();

        out.writeStartObject();
        out.writeStringProperty("model", request.model());

        out.writeArrayPropertyStart("messages");
        for (IrMessage message : projected) {
            for (IrMessage part : message.splitToolResults()) {
                writeMessage(part, out);
            }
        }
        out.writeEndArray();

        if (request.maxTokens() != null) {
            out.writeNumberProperty("max_completion_tokens", request.maxTokens());
        }
        if (request.temperature() != null) {
            out.writeNumberProperty("temperature", request.temperature());
        }
        if (request.topP() != null) {
            out.writeNumberProperty("top_p", request.topP());
        }
        if (!request.stop().isEmpty()) {
            out.writeArrayPropertyStart("stop");
            for (String stop : request.stop()) {
                out.writeString(stop);
            }
            out.writeEndArray();
        }
        if (!request.tools().isEmpty()) {
            out.writeArrayPropertyStart("tools");
            for (IrTool tool : request.tools()) {
                writeTool(tool, out);
            }
            out.writeEndArray();
            out.writeName("tool_choice");
            writeToolChoice(request.toolChoice(), out);
            if (request.parallelToolCalls() != null) {
                out.writeBooleanProperty("parallel_tool_calls", request.parallelToolCalls());
            }
        }
        if (request.stream()) {
            out.writeBooleanProperty("stream", true);
            out.writeObjectPropertyStart("stream_options");
            out.writeBooleanProperty("include_usage", true);
            out.writeEndObject();
        }
        out.writeEndObject();
    }

    @Override
    public IrResponse readResponse(JsonNode wire) {
        JsonFields.requireOnly(wire, "chat response", RESPONSE_FIELDS);
        String object = JsonFields.requireString(wire, "object", "chat response");
        if (!"chat.completion".equals(object)) {
            throw ProtocolException.invalidRequest(
                    "chat response object must be 'chat.completion'");
        }
        String id = JsonFields.requireString(wire, "id", "chat response");
        String model = JsonFields.requireString(wire, "model", "chat response");
        long created = JsonFields.requireInt(wire, "created", "chat response");
        JsonNode choices = JsonFields.requireArray(wire, "choices", "chat response");
        if (choices.size() != 1) {
            throw ProtocolException.invalidRequest(
                    "chat response must contain exactly one choice");
        }
        JsonNode choice = choices.get(0);
        JsonFields.requireOnly(choice, "chat choice", CHOICE_FIELDS);
        if (JsonFields.requireInt(choice, "index", "chat choice") != 0) {
            throw ProtocolException.invalidRequest("chat choice index must be 0");
        }
        JsonNode message = JsonFields.requireField(choice, "message", "chat choice");
        JsonFields.requireOnly(message, "chat response message", RESPONSE_MESSAGE_FIELDS);
        String role = JsonFields.requireString(message, "role", "chat response message");
        if (!"assistant".equals(role)) {
            throw ProtocolException.invalidRequest(
                    "chat response message role must be 'assistant'");
        }
        List<IrContentBlock> content = new ArrayList<>();
        content.addAll(readNullableContent(
                message.get("content"), "chat response message content"));
        if (message.has("refusal") && !message.get("refusal").isNull()) {
            content.add(new IrContentBlock.RefusalBlock(
                    JsonFields.requireString(message, "refusal", "chat response message")));
        }
        if (message.has("tool_calls") && !message.get("tool_calls").isNull()) {
            content.addAll(readToolCalls(message.get("tool_calls"), "chat response tool_calls"));
        }
        IrUsage usage = wire.has("usage") && !wire.get("usage").isNull()
                ? readUsage(wire.get("usage"))
                : IrUsage.empty(UsageSource.ESTIMATED);
        IrFinishReason finishReason = mapFinishReason(optionalNullableString(
                choice, "finish_reason", "chat choice"));
        return new IrResponse(id, model, created, List.copyOf(content), usage, finishReason);
    }

    @Override
    public JsonNode writeResponse(IrResponse response) {
        ObjectNode out = JsonSupport.objectNode();
        out.put("id", response.id());
        out.put("object", "chat.completion");
        out.put("created", response.createdAt());
        out.put("model", response.model());

        ObjectNode message = JsonSupport.objectNode();
        message.put("role", "assistant");
        StringBuilder text = new StringBuilder();
        ArrayNode toolCalls = null;
        StringBuilder refusal = new StringBuilder();
        boolean hasText = false;
        for (IrContentBlock block : response.content()) {
            switch (block) {
                case IrContentBlock.TextBlock textBlock -> {
                    hasText = true;
                    text.append(textBlock.text());
                }
                case IrContentBlock.ToolCallBlock toolCall -> {
                    if (toolCalls == null) {
                        toolCalls = JsonSupport.arrayNode();
                    }
                    toolCalls.add(writeToolCall(toolCall));
                }
                case IrContentBlock.RefusalBlock refusalBlock ->
                        refusal.append(refusalBlock.refusal());
                default -> throw ProtocolException.invalidRequest(
                        "chat response does not support " + block.type());
            }
        }
        if (hasText) {
            message.put("content", text.toString());
        } else {
            message.putNull("content");
        }
        if (toolCalls != null) {
            message.set("tool_calls", toolCalls);
        }
        if (!refusal.isEmpty()) {
            message.put("refusal", refusal.toString());
        }

        ArrayNode choices = out.putArray("choices");
        ObjectNode choice = choices.addObject();
        choice.put("index", 0);
        choice.set("message", message);
        choice.put("finish_reason", mapFinishReason(response.finishReason()));
        if (response.usage() != null) {
            out.set("usage", writeUsage(response.usage()));
        }
        return out;
    }

    @Override
    public IrError readError(JsonNode wire) {
        JsonFields.requireOnly(wire, "chat error", ERROR_ENVELOPE_FIELDS);
        JsonNode error = JsonFields.requireField(wire, "error", "chat error");
        JsonFields.requireOnly(error, "chat error body", ERROR_FIELDS);
        String message = JsonFields.requireString(error, "message", "chat error body");
        String type = optionalNullableString(error, "type", "chat error body");
        String code = optionalNullableString(error, "code", "chat error body");
        IrErrorType mapped = switch (type == null ? "" : type) {
            case "invalid_request_error", "invalid_request" -> IrErrorType.INVALID_REQUEST;
            case "authentication_error" -> IrErrorType.AUTHENTICATION;
            case "permission_error" -> IrErrorType.PERMISSION;
            case "not_found_error" -> IrErrorType.NOT_FOUND;
            case "rate_limit_error", "insufficient_quota" -> IrErrorType.RATE_LIMIT;
            case "timeout_error" -> IrErrorType.TIMEOUT;
            case "overloaded_error" -> IrErrorType.OVERLOADED;
            case "server_error", "api_error" -> IrErrorType.UPSTREAM_ERROR;
            default -> IrErrorType.UPSTREAM_ERROR;
        };
        boolean retryable = mapped == IrErrorType.RATE_LIMIT
                || mapped == IrErrorType.TIMEOUT
                || mapped == IrErrorType.OVERLOADED;
        return new IrError(mapped, code != null ? code : type, message, retryable, null);
    }

    @Override
    public JsonNode writeError(IrError error) {
        ObjectNode body = JsonSupport.objectNode();
        body.put("message", error.message());
        body.put("type", mapErrorType(error.type()));
        if (error.code() != null) {
            body.put("code", error.code());
        }
        ObjectNode envelope = JsonSupport.objectNode();
        envelope.set("error", body);
        return envelope;
    }

    @Override
    public ProtocolStreamReader streamReader() {
        return new OpenAiChatStreamReader();
    }

    @Override
    public ProtocolStreamWriter streamWriter(StreamWriteContext context) {
        if (context == null) {
            throw new IllegalArgumentException("context must not be null");
        }
        return new OpenAiChatStreamWriter(context);
    }

    private static boolean readStreamOptions(Utf8JsonCursor cursor) {
        cursor.requireObject("chat stream_options");
        boolean includeUsage = false;
        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            if ("include_usage".equals(field)) {
                includeUsage = cursor.readBoolean("chat stream_options", "include_usage");
            } else {
                throw ProtocolException.invalidRequest(
                        "chat stream_options contains unknown field '" + field + "'");
            }
        }
        return includeUsage;
    }

    private static List<String> readStop(Utf8JsonCursor cursor) {
        if (cursor.currentToken() == JsonToken.VALUE_STRING) {
            return List.of(cursor.readCurrentString());
        }
        if (cursor.currentToken() != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(
                    "chat stop must be a string or an array of strings");
        }
        List<String> values = new ArrayList<>();
        while (cursor.nextToken() != JsonToken.END_ARRAY) {
            if (cursor.currentToken() != JsonToken.VALUE_STRING) {
                throw ProtocolException.invalidRequest(
                        "chat stop must be a string or an array of strings");
            }
            values.add(cursor.readCurrentString());
        }
        return List.copyOf(values);
    }

    private static IrMessage readMessage(Utf8JsonCursor cursor, String context) {
        cursor.requireObject(context);
        String role = null;
        boolean hasContent = false;
        boolean contentNull = false;
        List<IrContentBlock> contentBlocks = null;
        JsonNode toolCallsNode = null;
        boolean hasToolCallId = false;
        JsonNode toolCallIdNode = null;
        JsonNode refusalNode = null;

        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            switch (field) {
                case "role" -> role = cursor.readRequiredString(context, "role");
                case "content" -> {
                    hasContent = true;
                    if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                        contentNull = true;
                        contentBlocks = null;
                    } else {
                        contentNull = false;
                        contentBlocks = readContent(cursor, context + " content");
                    }
                }
                case "tool_calls" -> toolCallsNode = cursor.readTree();
                case "tool_call_id" -> {
                    hasToolCallId = true;
                    toolCallIdNode = cursor.readTree();
                }
                case "refusal" -> refusalNode = cursor.readTree();
                default -> throw ProtocolException.invalidRequest(
                        context + " contains unknown field '" + field + "'");
            }
        }

        if (role == null) {
            throw ProtocolException.invalidRequest(context + " requires field 'role'");
        }
        return switch (role) {
            case "system" -> {
                if (!hasContent || contentNull) {
                    throw ProtocolException.invalidRequest(context + " requires field 'content'");
                }
                yield new IrMessage(IrRole.SYSTEM, contentBlocks);
            }
            case "developer" -> {
                if (!hasContent || contentNull) {
                    throw ProtocolException.invalidRequest(context + " requires field 'content'");
                }
                yield new IrMessage(IrRole.DEVELOPER, contentBlocks);
            }
            case "user" -> {
                if (!hasContent || contentNull) {
                    throw ProtocolException.invalidRequest(context + " requires field 'content'");
                }
                yield new IrMessage(IrRole.USER, contentBlocks);
            }
            case "assistant" -> {
                if (hasToolCallId) {
                    throw ProtocolException.invalidRequest(
                            context + " assistant message cannot contain tool_call_id");
                }
                List<IrContentBlock> combined = new ArrayList<>();
                if (hasContent && !contentNull && contentBlocks != null) {
                    combined.addAll(contentBlocks);
                }
                if (toolCallsNode != null && !toolCallsNode.isNull()) {
                    combined.addAll(readToolCalls(toolCallsNode, context + " tool_calls"));
                }
                if (refusalNode != null && !refusalNode.isNull()) {
                    if (!refusalNode.isString()) {
                        throw ProtocolException.invalidRequest(
                                context + " field 'refusal' must be a string");
                    }
                    combined.add(new IrContentBlock.RefusalBlock(refusalNode.asString()));
                }
                if (combined.isEmpty()) {
                    throw ProtocolException.invalidRequest(
                            context + " assistant message requires content, tool_calls, or refusal");
                }
                yield new IrMessage(IrRole.ASSISTANT, combined);
            }
            case "tool" -> {
                if ((toolCallsNode != null && !toolCallsNode.isNull())
                        || (refusalNode != null && !refusalNode.isNull())) {
                    throw ProtocolException.invalidRequest(
                            context + " tool message cannot contain tool_calls or refusal");
                }
                if (!hasToolCallId || toolCallIdNode == null || toolCallIdNode.isNull()) {
                    throw ProtocolException.invalidRequest(
                            context + " requires field 'tool_call_id'");
                }
                if (!toolCallIdNode.isString()) {
                    throw ProtocolException.invalidRequest(
                            context + " field 'tool_call_id' must be a string");
                }
                if (!hasContent || contentNull) {
                    throw ProtocolException.invalidRequest(context + " requires field 'content'");
                }
                yield new IrMessage(IrRole.TOOL, List.of(
                        new IrContentBlock.ToolResultBlock(
                                toolCallIdNode.asString(), contentBlocks, false)));
            }
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported role '" + role + "'");
        };
    }

    private static List<IrContentBlock> readContent(Utf8JsonCursor cursor, String context) {
        if (cursor.currentToken() == JsonToken.VALUE_STRING) {
            return List.of(new IrContentBlock.TextBlock(cursor.readRawText()));
        }
        if (cursor.currentToken() != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(
                    context + " must be a string or an array");
        }
        List<IrContentBlock> blocks = new ArrayList<>();
        int index = 0;
        while (cursor.nextToken() != JsonToken.END_ARRAY) {
            blocks.add(readContentPart(cursor, context + "[" + index + "]"));
            index++;
        }
        return List.copyOf(blocks);
    }

    private static IrContentBlock readContentPart(Utf8JsonCursor cursor, String context) {
        cursor.requireObject(context);
        int seenMask = 0;
        String type = null;
        JsonText text = null;
        JsonNode imageUrl = null;
        JsonNode file = null;

        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            switch (field) {
                case "type" -> {
                    seenMask |= PART_BIT_TYPE;
                    type = cursor.readRequiredString(context, "type");
                }
                case "text" -> {
                    seenMask |= PART_BIT_TEXT;
                    text = cursor.readRequiredRawText(context, "text");
                }
                case "image_url" -> {
                    seenMask |= PART_BIT_IMAGE_URL;
                    imageUrl = cursor.readTree();
                }
                case "file" -> {
                    seenMask |= PART_BIT_FILE;
                    file = cursor.readTree();
                }
                default -> throw ProtocolException.invalidRequest(
                        context + " contains unknown field '" + field + "'");
            }
        }
        if (type == null) {
            throw ProtocolException.invalidRequest(context + " requires field 'type'");
        }
        return switch (type) {
            case "text" -> {
                requirePartMask(seenMask, PART_MASK_TEXT, context);
                if (text == null) {
                    throw ProtocolException.invalidRequest(context + " requires field 'text'");
                }
                yield new IrContentBlock.TextBlock(text);
            }
            case "image_url" -> {
                requirePartMask(seenMask, PART_MASK_IMAGE_URL, context);
                if (imageUrl == null || imageUrl.isNull()) {
                    throw ProtocolException.invalidRequest(
                            context + " requires field 'image_url'");
                }
                JsonFields.requireOnly(imageUrl, context + " image_url", IMAGE_URL_FIELDS);
                String url = JsonFields.requireString(imageUrl, "url", context + " image_url");
                yield new IrContentBlock.ImageBlock(
                        parseImageUrl(url),
                        optionalNullableString(imageUrl, "detail", context + " image_url"));
            }
            case "file" -> {
                requirePartMask(seenMask, PART_MASK_FILE, context);
                if (file == null || file.isNull()) {
                    throw ProtocolException.invalidRequest(context + " requires field 'file'");
                }
                JsonFields.requireOnly(file, context + " file", FILE_FIELDS);
                yield new IrContentBlock.FileBlock(
                        new IrMediaSource.FileId(
                                JsonFields.requireString(file, "file_id", context + " file")),
                        optionalNullableString(file, "filename", context + " file"));
            }
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported content part type '" + type + "'");
        };
    }

    private static void requirePartMask(int seenMask, int allowedMask, String context) {
        int extra = seenMask & ~allowedMask;
        if (extra != 0) {
            String field = (extra & PART_BIT_TEXT) != 0 ? "text"
                    : (extra & PART_BIT_IMAGE_URL) != 0 ? "image_url"
                    : "file";
            throw ProtocolException.invalidRequest(
                    context + " contains unknown field '" + field + "'");
        }
    }

    private static Integer readMaxTokens(JsonNode wire) {
        Integer maxTokens = JsonFields.optionalInt(wire, "max_tokens", "chat request");
        Integer maxCompletionTokens = JsonFields.optionalInt(
                wire, "max_completion_tokens", "chat request");
        if (maxTokens != null && maxCompletionTokens != null) {
            throw ProtocolException.invalidRequest(
                    "chat request cannot contain both max_tokens and max_completion_tokens");
        }
        return maxTokens != null ? maxTokens : maxCompletionTokens;
    }

    private static List<String> readStop(JsonNode wire) {
        JsonNode stop = wire.get("stop");
        if (stop == null) {
            return List.of();
        }
        if (stop.isString()) {
            return List.of(stop.asString());
        }
        if (!stop.isArray()) {
            throw ProtocolException.invalidRequest(
                    "chat stop must be a string or an array of strings");
        }
        List<String> values = new ArrayList<>();
        for (JsonNode item : stop) {
            if (!item.isString()) {
                throw ProtocolException.invalidRequest(
                        "chat stop must be a string or an array of strings");
            }
            values.add(item.asString());
        }
        return List.copyOf(values);
    }

    private static IrMessage readMessage(JsonNode node, String context) {
        JsonFields.requireOnly(node, context, MESSAGE_FIELDS);
        String role = JsonFields.requireString(node, "role", context);
        return switch (role) {
            case "system" -> new IrMessage(
                    IrRole.SYSTEM,
                    readContent(JsonFields.requireField(node, "content", context),
                            context + " content"));
            case "developer" -> new IrMessage(
                    IrRole.DEVELOPER,
                    readContent(JsonFields.requireField(node, "content", context),
                            context + " content"));
            case "user" -> new IrMessage(
                    IrRole.USER,
                    readContent(JsonFields.requireField(node, "content", context),
                            context + " content"));
            case "assistant" -> readAssistantMessage(node, context);
            case "tool" -> readToolMessage(node, context);
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported role '" + role + "'");
        };
    }

    private static IrMessage readAssistantMessage(JsonNode node, String context) {
        if (node.has("tool_call_id")) {
            throw ProtocolException.invalidRequest(
                    context + " assistant message cannot contain tool_call_id");
        }
        List<IrContentBlock> content = new ArrayList<>();
        JsonNode contentNode = node.get("content");
        if (contentNode != null && !contentNode.isNull()) {
            content.addAll(readContent(contentNode, context + " content"));
        }
        if (node.has("tool_calls") && !node.get("tool_calls").isNull()) {
            content.addAll(readToolCalls(node.get("tool_calls"), context + " tool_calls"));
        }
        if (node.has("refusal") && !node.get("refusal").isNull()) {
            content.add(new IrContentBlock.RefusalBlock(
                    JsonFields.requireString(node, "refusal", context)));
        }
        if (content.isEmpty()) {
            throw ProtocolException.invalidRequest(
                    context + " assistant message requires content, tool_calls, or refusal");
        }
        return new IrMessage(IrRole.ASSISTANT, content);
    }

    private static IrMessage readToolMessage(JsonNode node, String context) {
        if ((node.has("tool_calls") && !node.get("tool_calls").isNull())
                || (node.has("refusal") && !node.get("refusal").isNull())) {
            throw ProtocolException.invalidRequest(
                    context + " tool message cannot contain tool_calls or refusal");
        }
        String toolCallId = JsonFields.requireString(node, "tool_call_id", context);
        List<IrContentBlock> content = readContent(
                JsonFields.requireField(node, "content", context), context + " content");
        return new IrMessage(IrRole.TOOL, List.of(
                new IrContentBlock.ToolResultBlock(toolCallId, content, false)));
    }

    private static List<IrContentBlock> readContent(JsonNode content, String context) {
        if (content.isString()) {
            return List.of(new IrContentBlock.TextBlock(content.asString()));
        }
        if (!content.isArray()) {
            throw ProtocolException.invalidRequest(
                    context + " must be a string or an array");
        }
        List<IrContentBlock> blocks = new ArrayList<>();
        for (int i = 0; i < content.size(); i++) {
            blocks.add(readContentPart(content.get(i), context + "[" + i + "]"));
        }
        return List.copyOf(blocks);
    }

    private static List<IrContentBlock> readNullableContent(JsonNode content, String context) {
        if (content == null || content.isNull()) {
            return List.of();
        }
        return readContent(content, context);
    }

    private static IrContentBlock readContentPart(JsonNode node, String context) {
        JsonFields.requireObject(node, context);
        String type = JsonFields.requireString(node, "type", context);
        return switch (type) {
            case "text" -> {
                JsonFields.requireOnly(node, context, TEXT_PART_FIELDS);
                yield new IrContentBlock.TextBlock(
                        JsonFields.requireString(node, "text", context));
            }
            case "image_url" -> {
                JsonFields.requireOnly(node, context, IMAGE_PART_FIELDS);
                JsonNode imageUrl = JsonFields.requireField(node, "image_url", context);
                JsonFields.requireOnly(imageUrl, context + " image_url", IMAGE_URL_FIELDS);
                String url = JsonFields.requireString(imageUrl, "url", context + " image_url");
                yield new IrContentBlock.ImageBlock(
                        parseImageUrl(url),
                        optionalNullableString(
                                imageUrl, "detail", context + " image_url"));
            }
            case "file" -> {
                JsonFields.requireOnly(node, context, FILE_PART_FIELDS);
                JsonNode file = JsonFields.requireField(node, "file", context);
                JsonFields.requireOnly(file, context + " file", FILE_FIELDS);
                yield new IrContentBlock.FileBlock(
                        new IrMediaSource.FileId(
                                JsonFields.requireString(file, "file_id", context + " file")),
                        optionalNullableString(file, "filename", context + " file"));
            }
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported content part type '" + type + "'");
        };
    }

    private static IrMediaSource parseImageUrl(String url) {
        if (url.startsWith("data:")) {
            int comma = url.indexOf(',');
            if (comma < 0) {
                throw ProtocolException.invalidRequest("chat image data URL is malformed");
            }
            String metadata = url.substring(5, comma);
            String data = url.substring(comma + 1);
            if (!metadata.endsWith(";base64")) {
                throw ProtocolException.invalidRequest(
                        "chat image data URL must be base64 encoded");
            }
            String mediaType = metadata.substring(0, metadata.length() - 7);
            if (mediaType.isBlank()) {
                throw ProtocolException.invalidRequest(
                        "chat image data URL requires a media type");
            }
            return new IrMediaSource.Base64(mediaType, data);
        }
        return new IrMediaSource.Url(null, url);
    }

    private static List<IrContentBlock> readToolCalls(JsonNode value, String context) {
        if (!value.isArray()) {
            throw ProtocolException.invalidRequest(context + " must be an array");
        }
        List<IrContentBlock> calls = new ArrayList<>();
        for (int i = 0; i < value.size(); i++) {
            JsonNode call = value.get(i);
            String callContext = context + "[" + i + "]";
            JsonFields.requireOnly(call, callContext, TOOL_CALL_FIELDS);
            String type = JsonFields.requireString(call, "type", callContext);
            if (!"function".equals(type)) {
                throw ProtocolException.invalidRequest(
                        callContext + " has unsupported tool call type '" + type + "'");
            }
            JsonNode function = JsonFields.requireField(call, "function", callContext);
            JsonFields.requireOnly(function, callContext + " function",
                    TOOL_CALL_FUNCTION_FIELDS);
            String arguments = JsonFields.requireString(function, "arguments", callContext);
            JsonNode parsed = arguments.isBlank() ? JsonSupport.objectNode()
                    : JsonSupport.parse(arguments);
            if (!parsed.isObject()) {
                throw ProtocolException.invalidRequest(
                        callContext + " function arguments must be a JSON object");
            }
            calls.add(new IrContentBlock.ToolCallBlock(
                    JsonFields.requireString(call, "id", callContext),
                    JsonFields.requireString(function, "name", callContext),
                    parsed));
        }
        return List.copyOf(calls);
    }

    private static List<IrTool> readTools(JsonNode toolsNode) {
        if (toolsNode == null) {
            return List.of();
        }
        if (!toolsNode.isArray()) {
            throw ProtocolException.invalidRequest("chat tools must be an array");
        }
        List<IrTool> tools = new ArrayList<>();
        for (int i = 0; i < toolsNode.size(); i++) {
            JsonNode tool = toolsNode.get(i);
            String context = "chat tool[" + i + "]";
            JsonFields.requireOnly(tool, context, TOOL_FIELDS);
            String type = JsonFields.requireString(tool, "type", context);
            if (!"function".equals(type)) {
                throw ProtocolException.invalidRequest(
                        context + " has unsupported type '" + type + "'");
            }
            JsonNode function = JsonFields.requireField(tool, "function", context);
            JsonFields.requireOnly(function, context + " function", TOOL_FUNCTION_FIELDS);
            JsonNode parameters = JsonFields.requireField(
                    function, "parameters", context + " function");
            if (!parameters.isObject()) {
                throw ProtocolException.invalidRequest(
                        context + " function parameters must be an object");
            }
            tools.add(new IrTool(
                    JsonFields.requireString(function, "name", context + " function"),
                    JsonFields.optionalString(function, "description", context + " function"),
                    parameters,
                    JsonFields.optionalBoolean(function, "strict", context + " function")));
        }
        return List.copyOf(tools);
    }

    private static IrToolChoice readToolChoice(JsonNode node, List<IrTool> tools) {
        if (node == null) {
            return IrToolChoice.auto();
        }
        if (node.isString()) {
            return switch (node.asString()) {
                case "auto" -> IrToolChoice.auto();
                case "none" -> IrToolChoice.none();
                case "required" -> IrToolChoice.required();
                default -> throw ProtocolException.invalidRequest(
                        "chat tool_choice has unsupported value '" + node.asString() + "'");
            };
        }
        if (!node.isObject()) {
            throw ProtocolException.invalidRequest(
                    "chat tool_choice must be a string or an object");
        }
        JsonFields.requireOnly(node, "chat tool_choice", TOOL_CHOICE_OBJECT_FIELDS);
        String type = JsonFields.requireString(node, "type", "chat tool_choice");
        if (!"function".equals(type)) {
            throw ProtocolException.invalidRequest(
                    "chat tool_choice has unsupported type '" + type + "'");
        }
        JsonNode function = JsonFields.requireField(node, "function", "chat tool_choice");
        JsonFields.requireOnly(function, "chat tool_choice function",
                TOOL_CHOICE_FUNCTION_FIELDS);
        IrToolChoice choice = IrToolChoice.named(
                JsonFields.requireString(function, "name", "chat tool_choice function"));
        if (tools.isEmpty()) {
            throw ProtocolException.invalidRequest(
                    "chat tool_choice requires at least one tool");
        }
        return choice;
    }

    private static IrUsage readUsage(Utf8JsonCursor cursor) {
        cursor.requireObject("chat usage");
        boolean hasPrompt = false;
        boolean hasCompletion = false;
        int prompt = 0;
        int completion = 0;
        int cached = 0;
        int reasoning = 0;
        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            switch (field) {
                case "prompt_tokens" -> {
                    prompt = cursor.readRequiredInt("chat usage", "prompt_tokens");
                    hasPrompt = true;
                }
                case "completion_tokens" -> {
                    completion = cursor.readRequiredInt("chat usage", "completion_tokens");
                    hasCompletion = true;
                }
                case "total_tokens" -> cursor.skipValue();
                case "prompt_tokens_details" -> {
                    if (cursor.currentToken() != JsonToken.VALUE_NULL) {
                        cursor.requireObject("chat prompt_tokens_details");
                        while (cursor.nextToken() != JsonToken.END_OBJECT) {
                            String df = cursor.currentName();
                            cursor.nextToken();
                            if ("cached_tokens".equals(df)) {
                                cached = cursor.readOptionalInt(
                                        "chat prompt_tokens_details", "cached_tokens");
                            } else {
                                throw ProtocolException.invalidRequest(
                                        "chat prompt_tokens_details contains unknown field '"
                                                + df + "'");
                            }
                        }
                    }
                }
                case "completion_tokens_details" -> {
                    if (cursor.currentToken() != JsonToken.VALUE_NULL) {
                        cursor.requireObject("chat completion_tokens_details");
                        while (cursor.nextToken() != JsonToken.END_OBJECT) {
                            String df = cursor.currentName();
                            cursor.nextToken();
                            if ("reasoning_tokens".equals(df)) {
                                reasoning = cursor.readOptionalInt(
                                        "chat completion_tokens_details", "reasoning_tokens");
                            } else {
                                throw ProtocolException.invalidRequest(
                                        "chat completion_tokens_details contains unknown field '"
                                                + df + "'");
                            }
                        }
                    }
                }
                default -> throw ProtocolException.invalidRequest(
                        "chat usage contains unknown field '" + field + "'");
            }
        }
        if (!hasPrompt) {
            throw ProtocolException.invalidRequest("chat usage requires field 'prompt_tokens'");
        }
        if (!hasCompletion) {
            throw ProtocolException.invalidRequest("chat usage requires field 'completion_tokens'");
        }
        return new IrUsage(prompt, completion, cached, 0, reasoning, UsageSource.UPSTREAM);
    }

    private static IrUsage readUsage(JsonNode node) {
        JsonFields.requireOnly(node, "chat usage", USAGE_FIELDS);
        int prompt = JsonFields.requireInt(node, "prompt_tokens", "chat usage");
        int completion = JsonFields.requireInt(node, "completion_tokens", "chat usage");
        int cached = 0;
        if (node.has("prompt_tokens_details") && !node.get("prompt_tokens_details").isNull()) {
            JsonNode details = node.get("prompt_tokens_details");
            JsonFields.requireOnly(details, "chat prompt_tokens_details",
                    PROMPT_DETAILS_FIELDS);
            cached = JsonFields.optionalInt(
                    details, "cached_tokens", "chat prompt_tokens_details") == null
                    ? 0
                    : JsonFields.optionalInt(
                    details, "cached_tokens", "chat prompt_tokens_details");
        }
        int reasoning = 0;
        if (node.has("completion_tokens_details")
                && !node.get("completion_tokens_details").isNull()) {
            JsonNode details = node.get("completion_tokens_details");
            JsonFields.requireOnly(details, "chat completion_tokens_details",
                    COMPLETION_DETAILS_FIELDS);
            reasoning = JsonFields.optionalInt(
                    details, "reasoning_tokens", "chat completion_tokens_details") == null
                    ? 0
                    : JsonFields.optionalInt(
                    details, "reasoning_tokens", "chat completion_tokens_details");
        }
        return new IrUsage(prompt, completion, cached, 0, reasoning, UsageSource.UPSTREAM);
    }

    private static void writeMessage(IrMessage message, JsonGenerator out) {
        if (message.role() == IrRole.TOOL) {
            if (message.content().size() != 1
                    || !(message.content().get(0) instanceof IrContentBlock.ToolResultBlock result)) {
                throw ProtocolException.invalidRequest(
                        "chat tool messages require exactly one tool_result block");
            }
            out.writeStartObject();
            out.writeStringProperty("role", "tool");
            out.writeStringProperty("tool_call_id", result.toolCallId());
            out.writeName("content");
            writeContent(result.content(), out);
            out.writeEndObject();
            return;
        }

        String role = switch (message.role()) {
            case SYSTEM -> "system";
            case DEVELOPER -> "developer";
            case USER -> "user";
            case ASSISTANT -> "assistant";
            case TOOL -> throw new IllegalStateException("handled above");
        };

        List<IrContentBlock> contentBlocks = new ArrayList<>(message.content().size());
        List<IrContentBlock.ToolCallBlock> toolCalls = null;
        StringBuilder refusal = null;
        boolean sawText = false;
        boolean sawNonText = false;
        for (IrContentBlock block : message.content()) {
            switch (block) {
                case IrContentBlock.TextBlock ignored -> {
                    sawText = true;
                    contentBlocks.add(block);
                }
                case IrContentBlock.ImageBlock ignored -> {
                    sawNonText = true;
                    contentBlocks.add(block);
                }
                case IrContentBlock.FileBlock ignored -> {
                    sawNonText = true;
                    contentBlocks.add(block);
                }
                case IrContentBlock.ToolCallBlock toolCall -> {
                    if (message.role() != IrRole.ASSISTANT) {
                        throw ProtocolException.invalidRequest(
                                "chat tool calls are only valid on assistant messages");
                    }
                    if (toolCalls == null) {
                        toolCalls = new ArrayList<>();
                    }
                    toolCalls.add(toolCall);
                }
                case IrContentBlock.RefusalBlock refusalBlock -> {
                    if (message.role() != IrRole.ASSISTANT) {
                        throw ProtocolException.invalidRequest(
                                "chat refusals are only valid on assistant messages");
                    }
                    if (refusal == null) {
                        refusal = new StringBuilder();
                    }
                    refusal.append(refusalBlock.refusal());
                }
                default -> throw ProtocolException.invalidRequest(
                        "chat request does not support " + block.type());
            }
        }

        if (!sawNonText && !sawText && message.role() != IrRole.ASSISTANT) {
            throw ProtocolException.invalidRequest(
                    "chat " + role + " message requires content");
        }

        out.writeStartObject();
        out.writeStringProperty("role", role);
        if (sawNonText) {
            out.writeName("content");
            writeContent(contentBlocks, out);
        } else if (sawText) {
            out.writeName("content");
            if (contentBlocks.size() == 1) {
                ((IrContentBlock.TextBlock) contentBlocks.get(0)).jsonText().writeTo(out);
            } else {
                List<JsonText> segments = new ArrayList<>(contentBlocks.size());
                for (IrContentBlock block : contentBlocks) {
                    segments.add(((IrContentBlock.TextBlock) block).jsonText());
                }
                JsonText.writeConcatenated(segments, out);
            }
        } else {
            out.writeNullProperty("content");
        }

        if (toolCalls != null && !toolCalls.isEmpty()) {
            out.writeArrayPropertyStart("tool_calls");
            for (IrContentBlock.ToolCallBlock toolCall : toolCalls) {
                writeToolCall(toolCall, out);
            }
            out.writeEndArray();
        }
        if (refusal != null && !refusal.isEmpty()) {
            out.writeStringProperty("refusal", refusal.toString());
        }
        out.writeEndObject();
    }

    private static void writeContent(List<IrContentBlock> blocks, JsonGenerator out) {
        out.writeStartArray();
        for (IrContentBlock block : blocks) {
            switch (block) {
                case IrContentBlock.TextBlock text -> {
                    out.writeStartObject();
                    out.writeStringProperty("type", "text");
                    text.jsonText().writePropertyTo("text", out);
                    out.writeEndObject();
                }
                case IrContentBlock.ImageBlock image -> {
                    out.writeStartObject();
                    out.writeStringProperty("type", "image_url");
                    out.writeObjectPropertyStart("image_url");
                    out.writeStringProperty("url", writeImageSource(image.source()));
                    if (image.detail() != null) {
                        out.writeStringProperty("detail", image.detail());
                    }
                    out.writeEndObject();
                    out.writeEndObject();
                }
                case IrContentBlock.FileBlock file -> {
                    if (!(file.source() instanceof IrMediaSource.FileId fileId)) {
                        throw ProtocolException.invalidRequest(
                                "chat file parts require a file_id source");
                    }
                    out.writeStartObject();
                    out.writeStringProperty("type", "file");
                    out.writeObjectPropertyStart("file");
                    out.writeStringProperty("file_id", fileId.fileId());
                    if (file.filename() != null) {
                        out.writeStringProperty("filename", file.filename());
                    }
                    out.writeEndObject();
                    out.writeEndObject();
                }
                default -> throw ProtocolException.invalidRequest(
                        "chat tool result does not support " + block.type());
            }
        }
        out.writeEndArray();
    }

    private static String writeImageSource(IrMediaSource source) {
        return switch (source) {
            case IrMediaSource.Base64 base64 -> "data:" + base64.mediaType()
                    + ";base64," + base64.data();
            case IrMediaSource.Url url -> url.url();
            case IrMediaSource.FileId ignored -> throw ProtocolException.invalidRequest(
                    "chat image sources do not support file_id");
        };
    }

    private static void writeToolCall(IrContentBlock.ToolCallBlock toolCall, JsonGenerator out) {
        out.writeStartObject();
        out.writeStringProperty("id", toolCall.id());
        out.writeStringProperty("type", "function");
        out.writeObjectPropertyStart("function");
        out.writeStringProperty("name", toolCall.name());
        out.writeStringProperty("arguments", JsonSupport.write(toolCall.arguments()));
        out.writeEndObject();
        out.writeEndObject();
    }

    private static ObjectNode writeToolCall(IrContentBlock.ToolCallBlock toolCall) {
        ObjectNode out = JsonSupport.objectNode();
        out.put("id", toolCall.id());
        out.put("type", "function");
        ObjectNode function = JsonSupport.objectNode();
        function.put("name", toolCall.name());
        function.put("arguments", JsonSupport.write(toolCall.arguments()));
        out.set("function", function);
        return out;
    }

    private static void writeTool(IrTool tool, JsonGenerator out) {
        out.writeStartObject();
        out.writeStringProperty("type", "function");
        out.writeObjectPropertyStart("function");
        out.writeStringProperty("name", tool.name());
        if (tool.description() != null) {
            out.writeStringProperty("description", tool.description());
        }
        out.writeName("parameters");
        out.writeTree(tool.inputSchema());
        if (tool.strict() != null) {
            out.writeBooleanProperty("strict", tool.strict());
        }
        out.writeEndObject();
        out.writeEndObject();
    }

    private static void writeToolChoice(IrToolChoice choice, JsonGenerator out) {
        switch (choice) {
            case IrToolChoice.Auto ignored -> out.writeString("auto");
            case IrToolChoice.None ignored -> out.writeString("none");
            case IrToolChoice.Required ignored -> out.writeString("required");
            case IrToolChoice.Named named -> {
                out.writeStartObject();
                out.writeStringProperty("type", "function");
                out.writeObjectPropertyStart("function");
                out.writeStringProperty("name", named.name());
                out.writeEndObject();
                out.writeEndObject();
            }
        }
    }

    private static void writeUsage(IrUsage usage, JsonGenerator gen) {
        gen.writeStartObject();
        gen.writeNumberProperty("prompt_tokens", usage.inputTokens());
        gen.writeNumberProperty("completion_tokens", usage.outputTokens());
        gen.writeNumberProperty("total_tokens", usage.totalTokens());
        if (usage.cacheReadTokens() > 0) {
            gen.writeObjectPropertyStart("prompt_tokens_details");
            gen.writeNumberProperty("cached_tokens", usage.cacheReadTokens());
            gen.writeEndObject();
        }
        if (usage.reasoningTokens() > 0) {
            gen.writeObjectPropertyStart("completion_tokens_details");
            gen.writeNumberProperty("reasoning_tokens", usage.reasoningTokens());
            gen.writeEndObject();
        }
        gen.writeEndObject();
    }

    private static ObjectNode writeUsage(IrUsage usage) {
        ObjectNode out = JsonSupport.objectNode();
        out.put("prompt_tokens", usage.inputTokens());
        out.put("completion_tokens", usage.outputTokens());
        out.put("total_tokens", usage.totalTokens());
        if (usage.cacheReadTokens() > 0) {
            out.set("prompt_tokens_details",
                    JsonSupport.objectNode().put("cached_tokens", usage.cacheReadTokens()));
        }
        if (usage.reasoningTokens() > 0) {
            out.set("completion_tokens_details",
                    JsonSupport.objectNode().put("reasoning_tokens", usage.reasoningTokens()));
        }
        return out;
    }

    private static IrFinishReason mapFinishReason(String finishReason) {
        if (finishReason == null) {
            return IrFinishReason.UNKNOWN;
        }
        return switch (finishReason) {
            case "stop" -> IrFinishReason.STOP;
            case "length" -> IrFinishReason.LENGTH;
            case "tool_calls", "function_call" -> IrFinishReason.TOOL_CALLS;
            case "content_filter" -> IrFinishReason.CONTENT_FILTER;
            default -> IrFinishReason.UNKNOWN;
        };
    }

    private static String mapFinishReason(IrFinishReason finishReason) {
        return switch (finishReason) {
            case STOP -> "stop";
            case LENGTH -> "length";
            case TOOL_CALLS -> "tool_calls";
            case CONTENT_FILTER, REFUSAL -> "content_filter";
            case ERROR, UNKNOWN -> "stop";
        };
    }

    private static String mapErrorType(IrErrorType type) {
        return switch (type) {
            case INVALID_REQUEST -> "invalid_request_error";
            case AUTHENTICATION -> "authentication_error";
            case PERMISSION -> "permission_error";
            case NOT_FOUND -> "not_found_error";
            case RATE_LIMIT -> "rate_limit_error";
            case TIMEOUT -> "timeout_error";
            case OVERLOADED -> "overloaded_error";
            case UPSTREAM_ERROR, INTERNAL, CANCELLED -> "server_error";
        };
    }

    private static String optionalNullableString(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null || value.isNull()) {
            return null;
        }
        if (!value.isString()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a string");
        }
        return value.asString();
    }

    private record ParsedToolCallDelta(int toolIndex, String callId, String name, String arguments) {
    }

    private final class OpenAiChatStreamReader implements ProtocolStreamReader {

        private String id;
        private String model;
        private long created;
        private boolean started;
        private boolean terminal;
        private boolean usageEmitted;
        private IrUsage usage;
        private IrFinishReason finishReason;

        private int nextBlockIndex;
        private Integer textBlockIndex;
        private Integer refusalBlockIndex;
        private final Map<Integer, ToolBlock> toolBlocks = new LinkedHashMap<>();

        @Override
        public void read(byte[] utf8Data, int offset, int length, Consumer<IrStreamEvent> sink) {
            if (utf8Data == null) {
                throw new IllegalArgumentException("utf8Data must not be null");
            }
            if (sink == null) {
                throw new IllegalArgumentException("sink must not be null");
            }
            if (terminal) {
                throw ProtocolException.invalidRequest(
                        "chat stream emitted an event after terminal event");
            }
            if (ProtocolStreamReader.isDoneSentinel(utf8Data, offset, length)) {
                finishStream(sink);
                return;
            }
            try (Utf8JsonCursor cursor = new Utf8JsonCursor(utf8Data, offset, length)) {
                if (cursor.nextToken() == null) {
                    throw ProtocolException.invalidRequest("JSON body must not be empty");
                }
                cursor.requireObject("chat chunk");

                String chunkObject = null;
                String chunkId = null;
                String chunkModel = null;
                boolean hasCreated = false;
                long chunkCreated = 0;
                boolean hasChoices = false;
                boolean hasChoice = false;
                String deltaContent = null;
                String deltaRefusal = null;
                List<ParsedToolCallDelta> toolCallDeltas = null;
                String choiceFinish = null;
                IrUsage chunkUsage = null;
                JsonNode errorNode = null;
                int topFieldCount = 0;

                while (cursor.nextToken() != JsonToken.END_OBJECT) {
                    String field = cursor.currentName();
                    cursor.nextToken();
                    topFieldCount++;
                    switch (field) {
                        case "error" -> errorNode = cursor.readTree();
                        case "object" -> chunkObject = cursor.readRequiredString(
                                "chat chunk", "object");
                        case "id" -> chunkId = cursor.readRequiredString("chat chunk", "id");
                        case "model" -> chunkModel = cursor.readRequiredString(
                                "chat chunk", "model");
                        case "created" -> {
                            chunkCreated = cursor.readRequiredLong("chat chunk", "created");
                            hasCreated = true;
                        }
                        case "system_fingerprint" -> cursor.skipValue();
                        case "usage" -> {
                            if (cursor.currentToken() != JsonToken.VALUE_NULL) {
                                chunkUsage = readUsage(cursor);
                            }
                        }
                        case "choices" -> {
                            cursor.requireArray("chat chunk", "choices");
                            hasChoices = true;
                            int choiceCount = 0;
                            while (cursor.nextToken() != JsonToken.END_ARRAY) {
                                choiceCount++;
                                if (choiceCount > 1) {
                                    throw ProtocolException.invalidRequest(
                                            "chat stream supports exactly one choice");
                                }
                                hasChoice = true;
                                cursor.requireObject("chat chunk choice");
                                boolean hasChoiceIndex = false;
                                int choiceIndex = 0;
                                boolean hasDelta = false;
                                while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                    String cf = cursor.currentName();
                                    cursor.nextToken();
                                    switch (cf) {
                                        case "index" -> {
                                            choiceIndex = cursor.readRequiredInt(
                                                    "chat chunk choice", "index");
                                            hasChoiceIndex = true;
                                        }
                                        case "finish_reason" -> choiceFinish =
                                                cursor.readNullableString(
                                                        "chat chunk choice", "finish_reason");
                                        case "logprobs" -> cursor.skipValue();
                                        case "delta" -> {
                                            if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                                                throw ProtocolException.invalidRequest(
                                                        "chat chunk choice requires field 'delta'");
                                            }
                                            cursor.requireObject("chat chunk delta");
                                            hasDelta = true;
                                            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                                String df = cursor.currentName();
                                                cursor.nextToken();
                                                switch (df) {
                                                    case "role" -> {
                                                        String role = cursor.readNullableString(
                                                                "chat chunk delta", "role");
                                                        if (role != null
                                                                && !"assistant".equals(role)) {
                                                            throw ProtocolException.invalidRequest(
                                                                    "chat stream delta role must be 'assistant'");
                                                        }
                                                    }
                                                    case "content" -> {
                                                        if (cursor.currentToken()
                                                                != JsonToken.VALUE_NULL) {
                                                            if (cursor.currentToken()
                                                                    != JsonToken.VALUE_STRING) {
                                                                throw ProtocolException.invalidRequest(
                                                                        "chat stream delta content must be a string");
                                                            }
                                                            deltaContent = cursor.readCurrentString();
                                                        }
                                                    }
                                                    case "refusal" -> {
                                                        if (cursor.currentToken()
                                                                != JsonToken.VALUE_NULL) {
                                                            if (cursor.currentToken()
                                                                    != JsonToken.VALUE_STRING) {
                                                                throw ProtocolException.invalidRequest(
                                                                        "chat stream delta refusal must be a string");
                                                            }
                                                            deltaRefusal = cursor.readCurrentString();
                                                        }
                                                    }
                                                    case "tool_calls" -> toolCallDeltas =
                                                            readToolCallDeltas(cursor);
                                                    default -> throw ProtocolException.invalidRequest(
                                                            "chat chunk delta contains unknown field '"
                                                                    + df + "'");
                                                }
                                            }
                                        }
                                        default -> throw ProtocolException.invalidRequest(
                                                "chat chunk choice contains unknown field '"
                                                        + cf + "'");
                                    }
                                }
                                if (!hasChoiceIndex) {
                                    throw ProtocolException.invalidRequest(
                                            "chat chunk choice requires field 'index'");
                                }
                                if (choiceIndex != 0) {
                                    throw ProtocolException.invalidRequest(
                                            "chat stream choice index must be 0");
                                }
                                if (!hasDelta) {
                                    throw ProtocolException.invalidRequest(
                                            "chat chunk choice requires field 'delta'");
                                }
                            }
                        }
                        default -> throw ProtocolException.invalidRequest(
                                "chat chunk contains unknown field '" + field + "'");
                    }
                }

                if (errorNode != null) {
                    if (topFieldCount > 1) {
                        throw ProtocolException.invalidRequest(
                                "chat error contains unknown field");
                    }
                    ObjectNode envelope = JsonSupport.objectNode();
                    envelope.set("error", errorNode);
                    terminal = true;
                    sink.accept(new IrStreamEvent.ErrorEvent(readError(envelope)));
                    return;
                }

                if (chunkObject == null) {
                    throw ProtocolException.invalidRequest("chat chunk requires field 'object'");
                }
                if (!"chat.completion.chunk".equals(chunkObject)) {
                    throw ProtocolException.invalidRequest(
                            "chat chunk object must be 'chat.completion.chunk'");
                }
                if (chunkId == null) {
                    throw ProtocolException.invalidRequest("chat chunk requires field 'id'");
                }
                if (chunkModel == null) {
                    throw ProtocolException.invalidRequest("chat chunk requires field 'model'");
                }
                if (!hasCreated) {
                    throw ProtocolException.invalidRequest("chat chunk requires field 'created'");
                }
                if (!hasChoices) {
                    throw ProtocolException.invalidRequest("chat chunk requires field 'choices'");
                }

                id = chunkId;
                model = chunkModel;
                created = chunkCreated;

                if (!started) {
                    started = true;
                    sink.accept(new IrStreamEvent.ResponseStart(id, model, created));
                    sink.accept(new IrStreamEvent.MessageStart(id, IrRole.ASSISTANT));
                }

                if (hasChoice) {
                    if (deltaContent != null && !deltaContent.isEmpty()) {
                        ensureTextBlock(sink);
                        sink.accept(new IrStreamEvent.ContentBlockDelta(
                                textBlockIndex, TEXT, deltaContent));
                    }
                    if (deltaRefusal != null && !deltaRefusal.isEmpty()) {
                        ensureRefusalBlock(sink);
                        sink.accept(new IrStreamEvent.ContentBlockDelta(
                                refusalBlockIndex, REFUSAL, deltaRefusal));
                    }
                    if (toolCallDeltas != null) {
                        emitToolCallDeltas(toolCallDeltas, sink);
                    }
                    if (choiceFinish != null) {
                        finishReason = mapFinishReason(choiceFinish);
                        closeAll(sink);
                    }
                }

                if (chunkUsage != null) {
                    usage = chunkUsage;
                    if (!usageEmitted) {
                        usageEmitted = true;
                        sink.accept(new IrStreamEvent.UsageEvent(usage));
                    }
                }
            }
        }

        private List<ParsedToolCallDelta> readToolCallDeltas(Utf8JsonCursor cursor) {
            if (cursor.currentToken() != JsonToken.START_ARRAY) {
                throw ProtocolException.invalidRequest(
                        "chat stream delta tool_calls must be an array");
            }
            List<ParsedToolCallDelta> deltas = new ArrayList<>(2);
            while (cursor.nextToken() != JsonToken.END_ARRAY) {
                cursor.requireObject("chat stream tool_call");
                boolean hasToolIndex = false;
                int toolIndex = 0;
                String callId = null;
                boolean hasFunction = false;
                String name = null;
                String arguments = null;
                while (cursor.nextToken() != JsonToken.END_OBJECT) {
                    String tf = cursor.currentName();
                    cursor.nextToken();
                    switch (tf) {
                        case "index" -> {
                            toolIndex = cursor.readRequiredInt("chat stream tool_call", "index");
                            hasToolIndex = true;
                        }
                        case "id" -> callId = cursor.readNullableString(
                                "chat stream tool_call", "id");
                        case "type" -> {
                            String type = cursor.readNullableString(
                                    "chat stream tool_call", "type");
                            if (type != null && !"function".equals(type)) {
                                throw ProtocolException.invalidRequest(
                                        "chat stream tool_call type must be 'function'");
                            }
                        }
                        case "function" -> {
                            if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                                throw ProtocolException.invalidRequest(
                                        "chat stream tool_call requires field 'function'");
                            }
                            cursor.requireObject("chat stream tool_call function");
                            hasFunction = true;
                            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                String ff = cursor.currentName();
                                cursor.nextToken();
                                switch (ff) {
                                    case "name" -> name = cursor.readNullableString(
                                            "chat stream tool_call function", "name");
                                    case "arguments" -> arguments = cursor.readNullableString(
                                            "chat stream tool_call function", "arguments");
                                    default -> throw ProtocolException.invalidRequest(
                                            "chat stream tool_call function contains unknown field '"
                                                    + ff + "'");
                                }
                            }
                        }
                        default -> throw ProtocolException.invalidRequest(
                                "chat stream tool_call contains unknown field '" + tf + "'");
                    }
                }
                if (!hasToolIndex) {
                    throw ProtocolException.invalidRequest(
                            "chat stream tool_call requires field 'index'");
                }
                if (!hasFunction) {
                    throw ProtocolException.invalidRequest(
                            "chat stream tool_call requires field 'function'");
                }
                deltas.add(new ParsedToolCallDelta(toolIndex, callId, name, arguments));
            }
            return deltas;
        }

        private void emitToolCallDeltas(
                List<ParsedToolCallDelta> deltas,
                Consumer<IrStreamEvent> sink
        ) {
            for (ParsedToolCallDelta delta : deltas) {
                ToolBlock block = toolBlocks.get(delta.toolIndex());
                if (block == null) {
                    if (delta.callId() == null || delta.name() == null) {
                        throw ProtocolException.invalidRequest(
                                "chat stream tool_call requires id and name on first delta");
                    }
                    closeText(sink);
                    closeRefusal(sink);
                    int irIndex = nextBlockIndex++;
                    block = new ToolBlock(irIndex, delta.callId(), delta.name());
                    toolBlocks.put(delta.toolIndex(), block);
                    sink.accept(new IrStreamEvent.ContentBlockStart(
                            irIndex, TOOL_CALL, delta.callId(), delta.name()));
                } else if (delta.callId() != null && !delta.callId().equals(block.id)) {
                    throw ProtocolException.invalidRequest(
                            "chat stream tool_call id changed mid-stream");
                } else if (delta.name() != null && !delta.name().equals(block.name)) {
                    throw ProtocolException.invalidRequest(
                            "chat stream tool_call name changed mid-stream");
                }
                if (delta.arguments() != null && !delta.arguments().isEmpty()) {
                    sink.accept(new IrStreamEvent.ToolInputDelta(
                            block.irIndex, delta.arguments()));
                }
            }
        }

        private void ensureTextBlock(Consumer<IrStreamEvent> sink) {
            if (textBlockIndex != null) {
                return;
            }
            closeToolBlocks(sink);
            closeRefusal(sink);
            textBlockIndex = nextBlockIndex++;
            sink.accept(new IrStreamEvent.ContentBlockStart(textBlockIndex, TEXT));
        }

        private void ensureRefusalBlock(Consumer<IrStreamEvent> sink) {
            if (refusalBlockIndex != null) {
                return;
            }
            closeText(sink);
            closeToolBlocks(sink);
            refusalBlockIndex = nextBlockIndex++;
            sink.accept(new IrStreamEvent.ContentBlockStart(refusalBlockIndex, REFUSAL));
        }

        private void closeText(Consumer<IrStreamEvent> sink) {
            if (textBlockIndex != null) {
                sink.accept(new IrStreamEvent.ContentBlockStop(textBlockIndex));
                textBlockIndex = null;
            }
        }

        private void closeRefusal(Consumer<IrStreamEvent> sink) {
            if (refusalBlockIndex != null) {
                sink.accept(new IrStreamEvent.ContentBlockStop(refusalBlockIndex));
                refusalBlockIndex = null;
            }
        }

        private void closeToolBlocks(Consumer<IrStreamEvent> sink) {
            if (toolBlocks.isEmpty()) {
                return;
            }
            List<ToolBlock> blocks = new ArrayList<>(toolBlocks.values());
            blocks.sort(Comparator.comparingInt(ToolBlock::irIndex));
            for (ToolBlock block : blocks) {
                if (block.open) {
                    sink.accept(new IrStreamEvent.ContentBlockStop(block.irIndex));
                    block.open = false;
                }
            }
            toolBlocks.clear();
        }

        private void closeAll(Consumer<IrStreamEvent> sink) {
            closeText(sink);
            closeRefusal(sink);
            closeToolBlocks(sink);
        }

        private void finishStream(Consumer<IrStreamEvent> sink) {
            closeAll(sink);
            if (usage != null && !usageEmitted) {
                usageEmitted = true;
                sink.accept(new IrStreamEvent.UsageEvent(usage));
            }
            terminal = true;
            sink.accept(new IrStreamEvent.ResponseCompleted(
                    finishReason == null ? IrFinishReason.UNKNOWN : finishReason));
        }
    }

    private static final class ToolBlock {
        private final int irIndex;
        private final String id;
        private final String name;
        private boolean open = true;

        private ToolBlock(int irIndex, String id, String name) {
            this.irIndex = irIndex;
            this.id = id;
            this.name = name;
        }

        private int irIndex() {
            return irIndex;
        }
    }

    private final class OpenAiChatStreamWriter implements ProtocolStreamWriter {

        private final StreamWriteContext context;
        private String id;
        private String model;
        private long created;
        private boolean started;
        private boolean terminal;
        private IrUsage usage;
        private int nextToolIndex;
        private final Map<Integer, Integer> toolIndexByBlock = new LinkedHashMap<>();

        private OpenAiChatStreamWriter(StreamWriteContext context) {
            this.context = context;
        }

        @Override
        public void writeTo(IrStreamEvent event, OutputStream sseOut) {
            if (event == null) {
                throw new IllegalArgumentException("event must not be null");
            }
            if (sseOut == null) {
                throw new IllegalArgumentException("sseOut must not be null");
            }
            if (terminal) {
                throw ProtocolException.invalidRequest(
                        "chat writer received an event after terminal event");
            }
            switch (event) {
                case IrStreamEvent.ResponseStart start -> start(start, sseOut);
                case IrStreamEvent.MessageStart ignored -> {
                }
                case IrStreamEvent.ContentBlockStart start -> contentBlockStart(start, sseOut);
                case IrStreamEvent.ContentBlockDelta delta -> contentBlockDelta(delta, sseOut);
                case IrStreamEvent.ContentBlockStop ignored -> {
                }
                case IrStreamEvent.ToolInputDelta delta -> toolInputDelta(delta, sseOut);
                case IrStreamEvent.ThinkingSignatureDelta ignored ->
                        throw ProtocolException.invalidRequest(
                                "chat does not support thinking signatures");
                case IrStreamEvent.ThinkingBlockCompleted ignored ->
                        throw ProtocolException.invalidRequest(
                                "chat does not support thinking replay");
                case IrStreamEvent.UsageEvent usageEvent -> usage = usageEvent.usage();
                case IrStreamEvent.ResponseCompleted completed -> complete(completed, sseOut);
                case IrStreamEvent.ErrorEvent error -> error(error, sseOut);
            }
        }

        private void start(IrStreamEvent.ResponseStart start, OutputStream sseOut) {
            id = start.id();
            model = start.model();
            created = start.createdAt();
            started = true;
            writeChunk(sseOut, null, gen -> gen.writeStringProperty("role", "assistant"));
        }

        private void contentBlockStart(
                IrStreamEvent.ContentBlockStart start,
                OutputStream sseOut
        ) {
            requireStarted();
            switch (start.type()) {
                case TEXT, REFUSAL -> {
                }
                case TOOL_CALL -> {
                    int toolIndex = nextToolIndex++;
                    toolIndexByBlock.put(start.index(), toolIndex);
                    writeChunk(sseOut, null, gen -> {
                        gen.writeArrayPropertyStart("tool_calls");
                        gen.writeStartObject();
                        gen.writeNumberProperty("index", toolIndex);
                        gen.writeStringProperty("id", start.id());
                        gen.writeStringProperty("type", "function");
                        gen.writeObjectPropertyStart("function");
                        gen.writeStringProperty("name", start.name());
                        gen.writeStringProperty("arguments", "");
                        gen.writeEndObject();
                        gen.writeEndObject();
                        gen.writeEndArray();
                    });
                }
                default -> throw ProtocolException.invalidRequest(
                        "chat does not support " + start.type() + " output blocks");
            }
        }

        private void contentBlockDelta(
                IrStreamEvent.ContentBlockDelta delta,
                OutputStream sseOut
        ) {
            requireStarted();
            switch (delta.type()) {
                case TEXT -> writeChunk(sseOut, null,
                        gen -> gen.writeStringProperty("content", delta.delta()));
                case REFUSAL -> writeChunk(sseOut, null,
                        gen -> gen.writeStringProperty("refusal", delta.delta()));
                default -> throw ProtocolException.invalidRequest(
                        "chat does not support " + delta.type() + " deltas");
            }
        }

        private void toolInputDelta(IrStreamEvent.ToolInputDelta delta, OutputStream sseOut) {
            requireStarted();
            Integer toolIndex = toolIndexByBlock.get(delta.index());
            if (toolIndex == null) {
                throw ProtocolException.invalidRequest(
                        "chat tool input delta references unknown block " + delta.index());
            }
            int resolvedToolIndex = toolIndex;
            writeChunk(sseOut, null, gen -> {
                gen.writeArrayPropertyStart("tool_calls");
                gen.writeStartObject();
                gen.writeNumberProperty("index", resolvedToolIndex);
                gen.writeObjectPropertyStart("function");
                gen.writeStringProperty("arguments", delta.partialJson());
                gen.writeEndObject();
                gen.writeEndObject();
                gen.writeEndArray();
            });
        }

        private void complete(IrStreamEvent.ResponseCompleted completed, OutputStream sseOut) {
            requireStarted();
            terminal = true;
            writeChunk(sseOut, mapFinishReason(completed.finishReason()), gen -> {
            });
            if (context.includeUsage() && usage != null) {
                writeUsageChunk(usage, sseOut);
            }
            SseFrameWriter.writeDone(sseOut);
        }

        private void error(IrStreamEvent.ErrorEvent error, OutputStream sseOut) {
            requireStarted();
            terminal = true;
            SseFrameWriter.writeJsonMessage(sseOut, gen -> {
                gen.writeStartObject();
                gen.writeObjectPropertyStart("error");
                gen.writeStringProperty("message", error.error().message());
                gen.writeStringProperty("type", mapErrorType(error.error().type()));
                if (error.error().code() != null) {
                    gen.writeStringProperty("code", error.error().code());
                }
                gen.writeEndObject();
                gen.writeEndObject();
            });
            SseFrameWriter.writeDone(sseOut);
        }

        private void writeChunk(
                OutputStream sseOut,
                String finishReason,
                Consumer<JsonGenerator> deltaWriter
        ) {
            String resolvedId = id == null ? "chatcmpl-unknown" : id;
            String resolvedModel = model == null ? context.model() : model;
            SseFrameWriter.writeJsonMessage(sseOut, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("id", resolvedId);
                gen.writeStringProperty("object", "chat.completion.chunk");
                gen.writeNumberProperty("created", created);
                gen.writeStringProperty("model", resolvedModel);
                gen.writeArrayPropertyStart("choices");
                gen.writeStartObject();
                gen.writeNumberProperty("index", 0);
                gen.writeObjectPropertyStart("delta");
                deltaWriter.accept(gen);
                gen.writeEndObject();
                if (finishReason == null) {
                    gen.writeNullProperty("finish_reason");
                } else {
                    gen.writeStringProperty("finish_reason", finishReason);
                }
                gen.writeEndObject();
                gen.writeEndArray();
                gen.writeEndObject();
            });
        }

        private void writeUsageChunk(IrUsage usage, OutputStream sseOut) {
            String resolvedId = id == null ? "chatcmpl-unknown" : id;
            String resolvedModel = model == null ? context.model() : model;
            SseFrameWriter.writeJsonMessage(sseOut, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("id", resolvedId);
                gen.writeStringProperty("object", "chat.completion.chunk");
                gen.writeNumberProperty("created", created);
                gen.writeStringProperty("model", resolvedModel);
                gen.writeArrayPropertyStart("choices");
                gen.writeEndArray();
                gen.writeName("usage");
                writeUsage(usage, gen);
                gen.writeEndObject();
            });
        }

        private void requireStarted() {
            if (!started) {
                throw ProtocolException.invalidRequest(
                        "chat stream writer requires ResponseStart before other events");
            }
        }
    }
}
