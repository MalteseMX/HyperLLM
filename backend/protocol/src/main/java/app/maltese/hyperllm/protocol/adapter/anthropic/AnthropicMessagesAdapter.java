package app.maltese.hyperllm.protocol.adapter.anthropic;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamReader;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamWriter;
import app.maltese.hyperllm.protocol.adapter.StreamWriteContext;
import app.maltese.hyperllm.protocol.capability.CapabilityRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrThinkingReplay;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrConversation;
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

import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.function.Consumer;

import static app.maltese.hyperllm.protocol.ir.IrContentType.FILE;
import static app.maltese.hyperllm.protocol.ir.IrContentType.IMAGE;
import static app.maltese.hyperllm.protocol.ir.IrContentType.TEXT;
import static app.maltese.hyperllm.protocol.ir.IrContentType.THINKING;
import static app.maltese.hyperllm.protocol.ir.IrContentType.TOOL_CALL;

/**
 * Anthropic Messages reader/writer.
 */
public final class AnthropicMessagesAdapter implements ProtocolAdapter {

    public static final int DEFAULT_MAX_TOKENS = 4096;

    private static final Set<String> REQUEST_FIELDS = Set.of(
            "model", "messages", "system", "max_tokens", "temperature", "top_p",
            "stop_sequences", "stream", "tools", "tool_choice");
    private static final Set<String> MESSAGE_FIELDS = Set.of("role", "content");
    private static final Set<String> TEXT_BLOCK_FIELDS = Set.of("type", "text");
    private static final Set<String> IMAGE_BLOCK_FIELDS = Set.of("type", "source");
    private static final Set<String> DOCUMENT_BLOCK_FIELDS = Set.of("type", "source", "title");
    private static final Set<String> TOOL_USE_FIELDS = Set.of("type", "id", "name", "input");
    private static final Set<String> TOOL_RESULT_FIELDS =
            Set.of("type", "tool_use_id", "content", "is_error");
    private static final Set<String> THINKING_BLOCK_FIELDS =
            Set.of("type", "thinking", "signature");
    private static final Set<String> IMAGE_SOURCE_BASE64_FIELDS =
            Set.of("type", "media_type", "data");
    private static final Set<String> IMAGE_SOURCE_URL_FIELDS = Set.of("type", "url");
    private static final Set<String> DOCUMENT_SOURCE_BASE64_FIELDS =
            Set.of("type", "media_type", "data");
    private static final Set<String> DOCUMENT_SOURCE_TEXT_FIELDS =
            Set.of("type", "media_type", "data");
    private static final Set<String> DOCUMENT_SOURCE_URL_FIELDS = Set.of("type", "url");
    private static final Set<String> DOCUMENT_SOURCE_FILE_FIELDS = Set.of("type", "file_id");
    private static final Set<String> TOOL_FIELDS = Set.of("name", "description", "input_schema");
    private static final Set<String> TOOL_CHOICE_FIELDS =
            Set.of("type", "name", "disable_parallel_tool_use");
    private static final Set<String> USAGE_FIELDS = Set.of(
            "input_tokens", "output_tokens",
            "cache_creation_input_tokens", "cache_read_input_tokens");
    private static final Set<String> RESPONSE_FIELDS = Set.of(
            "id", "type", "role", "model", "content",
            "stop_reason", "stop_sequence", "usage");
    private static final Set<String> ERROR_ENVELOPE_FIELDS = Set.of("type", "error");
    private static final Set<String> ERROR_FIELDS = Set.of("type", "message");

    private static final Set<String> MESSAGE_START_FIELDS = Set.of("type", "message");
    private static final Set<String> CONTENT_BLOCK_START_FIELDS =
            Set.of("type", "index", "content_block");
    private static final Set<String> CONTENT_BLOCK_DELTA_FIELDS =
            Set.of("type", "index", "delta");
    private static final Set<String> CONTENT_BLOCK_STOP_FIELDS = Set.of("type", "index");
    private static final Set<String> MESSAGE_DELTA_FIELDS = Set.of("type", "delta", "usage");
    private static final Set<String> PING_FIELDS = Set.of("type");

    private final CapabilityRegistry capabilities;

    public AnthropicMessagesAdapter() {
        this(CapabilityRegistry.defaults());
    }

    public AnthropicMessagesAdapter(CapabilityRegistry capabilities) {
        if (capabilities == null) {
            throw new IllegalArgumentException("capabilities must not be null");
        }
        this.capabilities = capabilities;
    }

    @Override
    public Protocol protocol() {
        return Protocol.ANTHROPIC_MESSAGES;
    }

    private static final int BIT_TYPE = 1 << 0;
    private static final int BIT_TEXT = 1 << 1;
    private static final int BIT_SOURCE = 1 << 2;
    private static final int BIT_TITLE = 1 << 3;
    private static final int BIT_ID = 1 << 4;
    private static final int BIT_NAME = 1 << 5;
    private static final int BIT_INPUT = 1 << 6;
    private static final int BIT_TOOL_USE_ID = 1 << 7;
    private static final int BIT_CONTENT = 1 << 8;
    private static final int BIT_IS_ERROR = 1 << 9;
    private static final int BIT_THINKING = 1 << 10;
    private static final int BIT_SIGNATURE = 1 << 11;

    private static final int MASK_TEXT_BLOCK = BIT_TYPE | BIT_TEXT;
    private static final int MASK_IMAGE_BLOCK = BIT_TYPE | BIT_SOURCE;
    private static final int MASK_DOCUMENT_BLOCK = BIT_TYPE | BIT_SOURCE | BIT_TITLE;
    private static final int MASK_TOOL_USE_BLOCK = BIT_TYPE | BIT_ID | BIT_NAME | BIT_INPUT;
    private static final int MASK_TOOL_RESULT_BLOCK =
            BIT_TYPE | BIT_TOOL_USE_ID | BIT_CONTENT | BIT_IS_ERROR;
    private static final int MASK_THINKING_BLOCK = BIT_TYPE | BIT_THINKING | BIT_SIGNATURE;

    @Override
    public IrRequest readRequest(byte[] utf8Body) {
        try (Utf8JsonCursor cursor = new Utf8JsonCursor(utf8Body)) {
            if (cursor.nextToken() == null) {
                throw ProtocolException.invalidRequest("JSON body must not be empty");
            }
            cursor.requireObject("anthropic request");

            String model = null;
            int maxTokens = DEFAULT_MAX_TOKENS;
            List<IrContentBlock> system = null;
            List<IrMessage> bodyMessages = null;
            JsonNode toolsNode = null;
            JsonNode toolChoiceNode = null;
            boolean stream = false;
            Double temperature = null;
            Double topP = null;
            List<String> stopSequences = List.of();

            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String field = cursor.currentName();
                cursor.nextToken();
                switch (field) {
                    case "model" -> model = cursor.readRequiredString("anthropic request", "model");
                    case "max_tokens" -> maxTokens = cursor.readInt("anthropic request", "max_tokens");
                    case "system" -> system = readSystem(cursor);
                    case "messages" -> {
                        cursor.requireArray("anthropic request", "messages");
                        bodyMessages = new ArrayList<>();
                        int index = 0;
                        while (cursor.nextToken() != JsonToken.END_ARRAY) {
                            bodyMessages.addAll(readMessages(
                                    cursor, "anthropic message[" + index + "]"));
                            index++;
                        }
                    }
                    case "temperature" -> temperature = cursor.readDouble("anthropic request", "temperature");
                    case "top_p" -> topP = cursor.readDouble("anthropic request", "top_p");
                    case "stop_sequences" -> stopSequences = cursor.readStringList(
                            "anthropic request", "stop_sequences");
                    case "stream" -> stream = cursor.readBoolean("anthropic request", "stream");
                    case "tools" -> toolsNode = cursor.readTree();
                    case "tool_choice" -> toolChoiceNode = cursor.readTree();
                    default -> throw ProtocolException.invalidRequest(
                            "anthropic request contains unknown field '" + field + "'");
                }
            }

            if (model == null) {
                throw ProtocolException.invalidRequest("anthropic request requires field 'model'");
            }
            if (maxTokens <= 0) {
                throw ProtocolException.invalidRequest("anthropic max_tokens must be positive");
            }
            if (bodyMessages == null) {
                throw ProtocolException.invalidRequest("anthropic request requires field 'messages'");
            }
            if (bodyMessages.isEmpty()) {
                throw ProtocolException.invalidRequest("anthropic request requires messages");
            }

            List<IrMessage> messages;
            if (system != null && !system.isEmpty()) {
                messages = new ArrayList<>(bodyMessages.size() + 1);
                messages.add(new IrMessage(IrRole.SYSTEM, system));
                messages.addAll(bodyMessages);
            } else {
                messages = bodyMessages;
            }

            List<IrTool> tools = readTools(toolsNode);
            ToolChoiceResult choice = readToolChoice(toolChoiceNode, tools);

            return new IrRequest(
                    model,
                    messages,
                    stream,
                    true,
                    maxTokens,
                    temperature,
                    topP,
                    stopSequences,
                    tools,
                    choice.choice(),
                    choice.parallel());
        }
    }

    @Override
    public IrRequest readRequest(JsonNode wire) {
        JsonFields.requireOnly(wire, "anthropic request", REQUEST_FIELDS);
        String model = JsonFields.requireString(wire, "model", "anthropic request");
        int maxTokens = JsonFields.optionalInt(wire, "max_tokens", "anthropic request") == null
                ? DEFAULT_MAX_TOKENS
                : JsonFields.optionalInt(wire, "max_tokens", "anthropic request");
        if (maxTokens <= 0) {
            throw ProtocolException.invalidRequest("anthropic max_tokens must be positive");
        }

        List<IrMessage> messages = new ArrayList<>();
        if (wire.has("system")) {
            List<IrContentBlock> system = readSystem(wire.get("system"));
            if (!system.isEmpty()) {
                messages.add(new IrMessage(IrRole.SYSTEM, system));
            }
        }
        JsonNode messageArray = JsonFields.requireArray(wire, "messages", "anthropic request");
        if (messageArray.size() == 0) {
            throw ProtocolException.invalidRequest("anthropic request requires messages");
        }
        for (int i = 0; i < messageArray.size(); i++) {
            messages.addAll(readMessages(messageArray.get(i), "anthropic message[" + i + "]"));
        }

        List<IrTool> tools = readTools(wire.get("tools"));
        ToolChoiceResult choice = readToolChoice(wire.get("tool_choice"), tools);
        boolean stream = Boolean.TRUE.equals(
                JsonFields.optionalBoolean(wire, "stream", "anthropic request"));

        return new IrRequest(
                model,
                messages,
                stream,
                true,
                maxTokens,
                JsonFields.optionalDouble(wire, "temperature", "anthropic request"),
                JsonFields.optionalDouble(wire, "top_p", "anthropic request"),
                JsonFields.stringList(wire, "stop_sequences", "anthropic request"),
                tools,
                choice.choice(),
                choice.parallel());
    }

    @Override
    public void writeRequest(IrRequest request, JsonGenerator out) {
        if (!request.state().isEmpty()) {
            throw ProtocolException.invalidRequest(
                    "anthropic does not support stateful request fields");
        }
        if (request.temperature() != null && request.temperature() > 1) {
            throw ProtocolException.invalidRequest(
                    "anthropic temperature must be between 0 and 1");
        }
        List<IrMessage> projected = request.messagesWithInstructions();
        List<IrContentBlock> system = new ArrayList<>();
        boolean sawNonSystem = false;
        for (IrMessage message : projected) {
            if (message.role() == IrRole.SYSTEM || message.role() == IrRole.DEVELOPER) {
                if (sawNonSystem) {
                    throw ProtocolException.invalidRequest(
                            "anthropic requires system/developer messages before other messages");
                }
                for (IrContentBlock block : message.content()) {
                    if (!(block instanceof IrContentBlock.TextBlock)) {
                        throw ProtocolException.invalidRequest(
                                "anthropic system content only supports text blocks");
                    }
                    system.add(block);
                }
            } else {
                sawNonSystem = true;
            }
        }

        out.writeStartObject();
        out.writeStringProperty("model", request.model());
        out.writeNumberProperty("max_tokens", request.maxTokens() == null
                ? DEFAULT_MAX_TOKENS
                : request.maxTokens());

        if (!system.isEmpty()) {
            out.writeArrayPropertyStart("system");
            for (IrContentBlock block : system) {
                writeContentBlock(block, out);
            }
            out.writeEndArray();
        }

        out.writeArrayPropertyStart("messages");
        for (IrMessage message : IrConversation.groupToolTurns(projected)) {
            if (message.role() == IrRole.SYSTEM || message.role() == IrRole.DEVELOPER) {
                continue;
            }
            writeMessage(message, out);
        }
        out.writeEndArray();

        if (!request.tools().isEmpty()) {
            out.writeArrayPropertyStart("tools");
            for (IrTool tool : request.tools()) {
                writeTool(tool, out);
            }
            out.writeEndArray();
            if (!(request.toolChoice() instanceof IrToolChoice.Auto)
                    || request.parallelToolCalls() != null) {
                out.writeName("tool_choice");
                writeToolChoice(request.toolChoice(), request.parallelToolCalls(), out);
            }
        }

        if (request.stream()) {
            out.writeBooleanProperty("stream", true);
        }
        if (request.temperature() != null) {
            out.writeNumberProperty("temperature", request.temperature());
        }
        if (request.topP() != null) {
            out.writeNumberProperty("top_p", request.topP());
        }
        if (!request.stop().isEmpty()) {
            out.writeArrayPropertyStart("stop_sequences");
            for (String stop : request.stop()) {
                out.writeString(stop);
            }
            out.writeEndArray();
        }
        out.writeEndObject();
    }

    @Override
    public IrResponse readResponse(JsonNode wire) {
        JsonFields.requireOnly(wire, "anthropic response", RESPONSE_FIELDS);
        String type = JsonFields.requireString(wire, "type", "anthropic response");
        if (!"message".equals(type)) {
            throw ProtocolException.invalidRequest(
                    "anthropic response type must be 'message'");
        }
        String role = JsonFields.requireString(wire, "role", "anthropic response");
        if (!"assistant".equals(role)) {
            throw ProtocolException.invalidRequest(
                    "anthropic response role must be 'assistant'");
        }
        String id = JsonFields.requireString(wire, "id", "anthropic response");
        String model = JsonFields.requireString(wire, "model", "anthropic response");
        List<IrContentBlock> content = readContentArray(
                JsonFields.requireArray(wire, "content", "anthropic response"),
                "anthropic response content");
        IrFinishReason finishReason = mapStopReason(
                JsonFields.optionalString(wire, "stop_reason", "anthropic response"));
        IrUsage usage = wire.has("usage")
                ? readUsage(wire.get("usage"))
                : IrUsage.empty(UsageSource.ESTIMATED);
        return new IrResponse(id, model, 0, content, usage, finishReason);
    }

    @Override
    public JsonNode writeResponse(IrResponse response) {
        ObjectNode out = JsonSupport.objectNode();
        out.put("id", response.id());
        out.put("type", "message");
        out.put("role", "assistant");
        out.put("model", response.model());
        ArrayNode content = out.putArray("content");
        for (IrContentBlock block : response.content()) {
            content.add(writeContentBlock(block));
        }
        out.put("stop_reason", mapFinishReason(response.finishReason()));
        out.putNull("stop_sequence");
        out.set("usage", writeUsage(response.usage()));
        return out;
    }

    @Override
    public IrError readError(JsonNode wire) {
        JsonFields.requireOnly(wire, "anthropic error", ERROR_ENVELOPE_FIELDS);
        if (!"error".equals(JsonFields.requireString(wire, "type", "anthropic error"))) {
            throw ProtocolException.invalidRequest(
                    "anthropic error type must be 'error'");
        }
        JsonNode error = JsonFields.requireField(wire, "error", "anthropic error");
        JsonFields.requireOnly(error, "anthropic error body", ERROR_FIELDS);
        String type = JsonFields.requireString(error, "type", "anthropic error body");
        String message = JsonFields.requireString(error, "message", "anthropic error body");
        IrErrorType mapped = switch (type) {
            case "invalid_request_error", "request_too_large" -> IrErrorType.INVALID_REQUEST;
            case "authentication_error" -> IrErrorType.AUTHENTICATION;
            case "permission_error" -> IrErrorType.PERMISSION;
            case "not_found_error" -> IrErrorType.NOT_FOUND;
            case "rate_limit_error" -> IrErrorType.RATE_LIMIT;
            case "timeout_error" -> IrErrorType.TIMEOUT;
            case "overloaded_error" -> IrErrorType.OVERLOADED;
            case "api_error" -> IrErrorType.UPSTREAM_ERROR;
            default -> IrErrorType.UPSTREAM_ERROR;
        };
        boolean retryable = mapped == IrErrorType.RATE_LIMIT
                || mapped == IrErrorType.TIMEOUT
                || mapped == IrErrorType.OVERLOADED;
        return new IrError(mapped, type, message, retryable, null);
    }

    @Override
    public JsonNode writeError(IrError error) {
        ObjectNode body = JsonSupport.objectNode()
                .put("type", mapErrorType(error.type()))
                .put("message", error.message());
        ObjectNode envelope = JsonSupport.objectNode().put("type", "error");
        envelope.set("error", body);
        return envelope;
    }

    @Override
    public ProtocolStreamReader streamReader() {
        return new AnthropicStreamReader();
    }

    @Override
    public ProtocolStreamWriter streamWriter(StreamWriteContext context) {
        if (context == null) {
            throw new IllegalArgumentException("context must not be null");
        }
        return new AnthropicStreamWriter();
    }

    private static List<IrContentBlock> readSystem(Utf8JsonCursor cursor) {
        if (cursor.currentToken() == JsonToken.VALUE_STRING) {
            return List.of(new IrContentBlock.TextBlock(cursor.readRawText()));
        }
        if (cursor.currentToken() != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(
                    "anthropic system must be a string or an array of text blocks");
        }
        List<IrContentBlock> blocks = new ArrayList<>();
        int index = 0;
        while (cursor.nextToken() != JsonToken.END_ARRAY) {
            String context = "anthropic system[" + index + "]";
            cursor.requireObject(context);
            String type = null;
            JsonText text = null;
            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String field = cursor.currentName();
                cursor.nextToken();
                switch (field) {
                    case "type" -> type = cursor.readRequiredString(context, "type");
                    case "text" -> text = cursor.readRequiredRawText(context, "text");
                    default -> throw ProtocolException.invalidRequest(
                            context + " contains unknown field '" + field + "'");
                }
            }
            if (type == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'type'");
            }
            if (!"text".equals(type)) {
                throw ProtocolException.invalidRequest(context + " must be a text block");
            }
            if (text == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'text'");
            }
            blocks.add(new IrContentBlock.TextBlock(text));
            index++;
        }
        return List.copyOf(blocks);
    }

    private static List<IrMessage> readMessages(Utf8JsonCursor cursor, String context) {
        cursor.requireObject(context);
        String role = null;
        List<IrContentBlock> content = null;
        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            switch (field) {
                case "role" -> role = cursor.readRequiredString(context, "role");
                case "content" -> {
                    if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                        throw ProtocolException.invalidRequest(
                                context + " requires field 'content'");
                    }
                    content = readContent(cursor, context + " content");
                }
                default -> throw ProtocolException.invalidRequest(
                        context + " contains unknown field '" + field + "'");
            }
        }
        if (role == null) {
            throw ProtocolException.invalidRequest(context + " requires field 'role'");
        }
        if (content == null) {
            throw ProtocolException.invalidRequest(context + " requires field 'content'");
        }
        if ("assistant".equals(role)) {
            return List.of(new IrMessage(IrRole.ASSISTANT, content));
        }
        if (!"user".equals(role)) {
            throw ProtocolException.invalidRequest(
                    context + " has unsupported role '" + role + "'");
        }

        IrRole irRole = !content.isEmpty() && content.stream()
                .allMatch(IrContentBlock.ToolResultBlock.class::isInstance)
                ? IrRole.TOOL : IrRole.USER;
        try {
            return List.of(new IrMessage(irRole, content));
        } catch (IllegalArgumentException e) {
            throw ProtocolException.invalidRequest(context + " " + e.getMessage());
        }
    }

    private static List<IrContentBlock> readContent(Utf8JsonCursor cursor, String context) {
        if (cursor.currentToken() == JsonToken.VALUE_STRING) {
            return List.of(new IrContentBlock.TextBlock(cursor.readRawText()));
        }
        if (cursor.currentToken() != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(
                    context + " must be a string or an array");
        }
        return readContentArray(cursor, context);
    }

    private static List<IrContentBlock> readContentArray(Utf8JsonCursor cursor, String context) {
        List<IrContentBlock> blocks = new ArrayList<>();
        int index = 0;
        while (cursor.nextToken() != JsonToken.END_ARRAY) {
            blocks.add(readContentBlock(cursor, context + "[" + index + "]"));
            index++;
        }
        return List.copyOf(blocks);
    }

    private static IrContentBlock readContentBlock(Utf8JsonCursor cursor, String context) {
        cursor.requireObject(context);
        int seenMask = 0;
        String type = null;
        JsonText text = null;
        JsonNode source = null;
        String title = null;
        String id = null;
        String name = null;
        JsonNode input = null;
        String toolUseId = null;
        List<IrContentBlock> toolResultContent = null;
        boolean isError = false;
        String thinking = null;
        String signature = null;

        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            switch (field) {
                case "type" -> {
                    seenMask |= BIT_TYPE;
                    type = cursor.readRequiredString(context, "type");
                }
                case "text" -> {
                    seenMask |= BIT_TEXT;
                    text = cursor.readRequiredRawText(context, "text");
                }
                case "source" -> {
                    seenMask |= BIT_SOURCE;
                    source = cursor.readTree();
                }
                case "title" -> {
                    seenMask |= BIT_TITLE;
                    title = cursor.readString(context, "title");
                }
                case "id" -> {
                    seenMask |= BIT_ID;
                    id = cursor.readRequiredString(context, "id");
                }
                case "name" -> {
                    seenMask |= BIT_NAME;
                    name = cursor.readRequiredString(context, "name");
                }
                case "input" -> {
                    seenMask |= BIT_INPUT;
                    input = cursor.readTree();
                }
                case "tool_use_id" -> {
                    seenMask |= BIT_TOOL_USE_ID;
                    toolUseId = cursor.readRequiredString(context, "tool_use_id");
                }
                case "content" -> {
                    seenMask |= BIT_CONTENT;
                    toolResultContent = readToolResultContent(cursor, context + " content");
                }
                case "is_error" -> {
                    seenMask |= BIT_IS_ERROR;
                    isError = cursor.readBoolean(context, "is_error");
                }
                case "thinking" -> {
                    seenMask |= BIT_THINKING;
                    thinking = cursor.readRequiredString(context, "thinking");
                }
                case "signature" -> {
                    seenMask |= BIT_SIGNATURE;
                    signature = cursor.readString(context, "signature");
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
                requireAllowedMask(seenMask, MASK_TEXT_BLOCK, context);
                if (text == null) {
                    throw ProtocolException.invalidRequest(context + " requires field 'text'");
                }
                yield new IrContentBlock.TextBlock(text);
            }
            case "image" -> {
                requireAllowedMask(seenMask, MASK_IMAGE_BLOCK, context);
                if (source == null || source.isNull()) {
                    throw ProtocolException.invalidRequest(context + " requires field 'source'");
                }
                yield new IrContentBlock.ImageBlock(readImageSource(source, context), null);
            }
            case "document" -> {
                requireAllowedMask(seenMask, MASK_DOCUMENT_BLOCK, context);
                if (source == null || source.isNull()) {
                    throw ProtocolException.invalidRequest(context + " requires field 'source'");
                }
                yield new IrContentBlock.FileBlock(readDocumentSource(source, context), title);
            }
            case "tool_use" -> {
                requireAllowedMask(seenMask, MASK_TOOL_USE_BLOCK, context);
                if (id == null) {
                    throw ProtocolException.invalidRequest(context + " requires field 'id'");
                }
                if (name == null) {
                    throw ProtocolException.invalidRequest(context + " requires field 'name'");
                }
                if (input == null || input.isNull()) {
                    throw ProtocolException.invalidRequest(context + " requires field 'input'");
                }
                if (!input.isObject()) {
                    throw ProtocolException.invalidRequest(
                            context + " field 'input' must be an object");
                }
                yield new IrContentBlock.ToolCallBlock(id, name, input);
            }
            case "tool_result" -> {
                requireAllowedMask(seenMask, MASK_TOOL_RESULT_BLOCK, context);
                if (toolUseId == null) {
                    throw ProtocolException.invalidRequest(
                            context + " requires field 'tool_use_id'");
                }
                yield new IrContentBlock.ToolResultBlock(
                        toolUseId,
                        toolResultContent == null ? List.of() : toolResultContent,
                        isError);
            }
            case "thinking" -> {
                requireAllowedMask(seenMask, MASK_THINKING_BLOCK, context);
                if (thinking == null) {
                    throw ProtocolException.invalidRequest(context + " requires field 'thinking'");
                }
                yield new IrContentBlock.ThinkingBlock(
                        thinking, new IrThinkingReplay.Anthropic(signature));
            }
            case "redacted_thinking" -> throw ProtocolException.invalidRequest(
                    context + " redacted_thinking is not supported by ir-v1");
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported content type '" + type + "'");
        };
    }

    private static List<IrContentBlock> readToolResultContent(
            Utf8JsonCursor cursor, String context
    ) {
        if (cursor.currentToken() == JsonToken.VALUE_NULL) {
            return List.of();
        }
        if (cursor.currentToken() == JsonToken.VALUE_STRING) {
            return List.of(new IrContentBlock.TextBlock(cursor.readRawText()));
        }
        if (cursor.currentToken() != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(context + " must be a string or an array");
        }
        return readContentArray(cursor, context);
    }

    private static void requireAllowedMask(int seenMask, int allowedMask, String context) {
        int extra = seenMask & ~allowedMask;
        if (extra != 0) {
            throw ProtocolException.invalidRequest(
                    context + " contains unknown field '" + firstBitName(extra) + "'");
        }
    }

    private static String firstBitName(int mask) {
        if ((mask & BIT_TEXT) != 0) return "text";
        if ((mask & BIT_SOURCE) != 0) return "source";
        if ((mask & BIT_TITLE) != 0) return "title";
        if ((mask & BIT_ID) != 0) return "id";
        if ((mask & BIT_NAME) != 0) return "name";
        if ((mask & BIT_INPUT) != 0) return "input";
        if ((mask & BIT_TOOL_USE_ID) != 0) return "tool_use_id";
        if ((mask & BIT_CONTENT) != 0) return "content";
        if ((mask & BIT_IS_ERROR) != 0) return "is_error";
        if ((mask & BIT_THINKING) != 0) return "thinking";
        if ((mask & BIT_SIGNATURE) != 0) return "signature";
        return "type";
    }

    private static List<IrContentBlock> readSystem(JsonNode system) {
        if (system.isString()) {
            return List.of(new IrContentBlock.TextBlock(system.asString()));
        }
        if (!system.isArray()) {
            throw ProtocolException.invalidRequest(
                    "anthropic system must be a string or an array of text blocks");
        }
        List<IrContentBlock> blocks = new ArrayList<>();
        for (int i = 0; i < system.size(); i++) {
            JsonNode block = system.get(i);
            String context = "anthropic system[" + i + "]";
            JsonFields.requireOnly(block, context, TEXT_BLOCK_FIELDS);
            if (!"text".equals(JsonFields.requireString(block, "type", context))) {
                throw ProtocolException.invalidRequest(context + " must be a text block");
            }
            blocks.add(new IrContentBlock.TextBlock(
                    JsonFields.requireString(block, "text", context)));
        }
        return List.copyOf(blocks);
    }

    private static List<IrMessage> readMessages(JsonNode node, String context) {
        JsonFields.requireOnly(node, context, MESSAGE_FIELDS);
        String role = JsonFields.requireString(node, "role", context);
        List<IrContentBlock> content = readContent(
                JsonFields.requireField(node, "content", context), context + " content");
        if ("assistant".equals(role)) {
            return List.of(new IrMessage(IrRole.ASSISTANT, content));
        }
        if (!"user".equals(role)) {
            throw ProtocolException.invalidRequest(
                    context + " has unsupported role '" + role + "'");
        }

        IrRole irRole = !content.isEmpty() && content.stream()
                .allMatch(IrContentBlock.ToolResultBlock.class::isInstance)
                ? IrRole.TOOL : IrRole.USER;
        try {
            return List.of(new IrMessage(irRole, content));
        } catch (IllegalArgumentException e) {
            throw ProtocolException.invalidRequest(context + " " + e.getMessage());
        }
    }

    private static List<IrContentBlock> readContent(JsonNode content, String context) {
        if (content.isString()) {
            return List.of(new IrContentBlock.TextBlock(content.asString()));
        }
        if (!content.isArray()) {
            throw ProtocolException.invalidRequest(
                    context + " must be a string or an array");
        }
        return readContentArray(content, context);
    }

    private static List<IrContentBlock> readContentArray(JsonNode array, String context) {
        List<IrContentBlock> blocks = new ArrayList<>();
        for (int i = 0; i < array.size(); i++) {
            blocks.add(readContentBlock(array.get(i), context + "[" + i + "]"));
        }
        return List.copyOf(blocks);
    }

    private static IrContentBlock readContentBlock(JsonNode node, String context) {
        JsonFields.requireObject(node, context);
        String type = JsonFields.requireString(node, "type", context);
        return switch (type) {
            case "text" -> {
                JsonFields.requireOnly(node, context, TEXT_BLOCK_FIELDS);
                yield new IrContentBlock.TextBlock(
                        JsonFields.requireString(node, "text", context));
            }
            case "image" -> {
                JsonFields.requireOnly(node, context, IMAGE_BLOCK_FIELDS);
                yield new IrContentBlock.ImageBlock(
                        readImageSource(JsonFields.requireField(node, "source", context), context),
                        null);
            }
            case "document" -> {
                JsonFields.requireOnly(node, context, DOCUMENT_BLOCK_FIELDS);
                yield new IrContentBlock.FileBlock(
                        readDocumentSource(
                                JsonFields.requireField(node, "source", context), context),
                        JsonFields.optionalString(node, "title", context));
            }
            case "tool_use" -> {
                JsonFields.requireOnly(node, context, TOOL_USE_FIELDS);
                JsonNode input = JsonFields.requireField(node, "input", context);
                if (!input.isObject()) {
                    throw ProtocolException.invalidRequest(
                            context + " field 'input' must be an object");
                }
                yield new IrContentBlock.ToolCallBlock(
                        JsonFields.requireString(node, "id", context),
                        JsonFields.requireString(node, "name", context),
                        input);
            }
            case "tool_result" -> {
                JsonFields.requireOnly(node, context, TOOL_RESULT_FIELDS);
                yield new IrContentBlock.ToolResultBlock(
                        JsonFields.requireString(node, "tool_use_id", context),
                        readToolResultContent(node.get("content"), context + " content"),
                        Boolean.TRUE.equals(JsonFields.optionalBoolean(
                                node, "is_error", context)));
            }
            case "thinking" -> {
                JsonFields.requireOnly(node, context, THINKING_BLOCK_FIELDS);
                yield new IrContentBlock.ThinkingBlock(
                        JsonFields.requireString(node, "thinking", context),
                        new IrThinkingReplay.Anthropic(
                                JsonFields.optionalString(node, "signature", context)));
            }
            case "redacted_thinking" -> throw ProtocolException.invalidRequest(
                    context + " redacted_thinking is not supported by ir-v1");
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported content type '" + type + "'");
        };
    }

    private static List<IrContentBlock> readToolResultContent(JsonNode content, String context) {
        if (content == null || content.isNull()) {
            return List.of();
        }
        if (content.isString()) {
            return List.of(new IrContentBlock.TextBlock(content.asString()));
        }
        if (!content.isArray()) {
            throw ProtocolException.invalidRequest(
                    context + " must be a string or an array");
        }
        return readContentArray(content, context);
    }

    private static IrMediaSource readImageSource(JsonNode source, String context) {
        JsonFields.requireObject(source, context + " source");
        String type = JsonFields.requireString(source, "type", context + " source");
        return switch (type) {
            case "base64" -> {
                JsonFields.requireOnly(source, context + " image source",
                        IMAGE_SOURCE_BASE64_FIELDS);
                yield new IrMediaSource.Base64(
                        JsonFields.requireString(source, "media_type", context + " image source"),
                        JsonFields.requireString(source, "data", context + " image source"));
            }
            case "url" -> {
                JsonFields.requireOnly(source, context + " image source",
                        IMAGE_SOURCE_URL_FIELDS);
                yield new IrMediaSource.Url(
                        null,
                        JsonFields.requireString(source, "url", context + " image source"));
            }
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported image source type '" + type + "'");
        };
    }

    private static IrMediaSource readDocumentSource(JsonNode source, String context) {
        JsonFields.requireObject(source, context + " source");
        String type = JsonFields.requireString(source, "type", context + " source");
        return switch (type) {
            case "base64" -> {
                JsonFields.requireOnly(source, context + " document source",
                        DOCUMENT_SOURCE_BASE64_FIELDS);
                yield new IrMediaSource.Base64(
                        JsonFields.requireString(source, "media_type", context + " document source"),
                        JsonFields.requireString(source, "data", context + " document source"));
            }
            case "text" -> {
                JsonFields.requireOnly(source, context + " document source",
                        DOCUMENT_SOURCE_TEXT_FIELDS);
                yield new IrMediaSource.Base64(
                        JsonFields.requireString(source, "media_type", context + " document source"),
                        JsonFields.requireString(source, "data", context + " document source"));
            }
            case "url" -> {
                JsonFields.requireOnly(source, context + " document source",
                        DOCUMENT_SOURCE_URL_FIELDS);
                yield new IrMediaSource.Url(
                        null,
                        JsonFields.requireString(source, "url", context + " document source"));
            }
            case "file" -> {
                JsonFields.requireOnly(source, context + " document source",
                        DOCUMENT_SOURCE_FILE_FIELDS);
                yield new IrMediaSource.FileId(
                        JsonFields.requireString(source, "file_id", context + " document source"));
            }
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported document source type '" + type + "'");
        };
    }

    private static List<IrTool> readTools(JsonNode toolsNode) {
        if (toolsNode == null) {
            return List.of();
        }
        if (!toolsNode.isArray()) {
            throw ProtocolException.invalidRequest("anthropic tools must be an array");
        }
        List<IrTool> tools = new ArrayList<>();
        for (int i = 0; i < toolsNode.size(); i++) {
            JsonNode tool = toolsNode.get(i);
            String context = "anthropic tool[" + i + "]";
            JsonFields.requireOnly(tool, context, TOOL_FIELDS);
            JsonNode schema = JsonFields.requireField(tool, "input_schema", context);
            if (!schema.isObject()) {
                throw ProtocolException.invalidRequest(
                        context + " field 'input_schema' must be an object");
            }
            tools.add(new IrTool(
                    JsonFields.requireString(tool, "name", context),
                    JsonFields.optionalString(tool, "description", context),
                    schema,
                    null));
        }
        return List.copyOf(tools);
    }

    private static ToolChoiceResult readToolChoice(JsonNode node, List<IrTool> tools) {
        if (node == null) {
            return new ToolChoiceResult(IrToolChoice.auto(), null);
        }
        JsonFields.requireOnly(node, "anthropic tool_choice", TOOL_CHOICE_FIELDS);
        String type = JsonFields.requireString(node, "type", "anthropic tool_choice");
        Boolean disableParallel = JsonFields.optionalBoolean(
                node, "disable_parallel_tool_use", "anthropic tool_choice");
        IrToolChoice choice = switch (type) {
            case "auto" -> IrToolChoice.auto();
            case "none" -> IrToolChoice.none();
            case "any" -> IrToolChoice.required();
            case "tool" -> IrToolChoice.named(
                    JsonFields.requireString(node, "name", "anthropic tool_choice"));
            default -> throw ProtocolException.invalidRequest(
                    "anthropic tool_choice has unsupported type '" + type + "'");
        };
        if (!(choice instanceof IrToolChoice.Auto) && tools.isEmpty()) {
            throw ProtocolException.invalidRequest(
                    "anthropic tool_choice requires at least one tool");
        }
        return new ToolChoiceResult(choice, disableParallel == null ? null : !disableParallel);
    }

    private static IrUsage readUsage(Utf8JsonCursor cursor) {
        cursor.requireObject("anthropic usage");
        boolean hasInput = false;
        boolean hasOutput = false;
        int input = 0;
        int output = 0;
        int cacheWrite = 0;
        int cacheRead = 0;
        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            switch (field) {
                case "input_tokens" -> {
                    input = cursor.readRequiredInt("anthropic usage", "input_tokens");
                    hasInput = true;
                }
                case "output_tokens" -> {
                    output = cursor.readRequiredInt("anthropic usage", "output_tokens");
                    hasOutput = true;
                }
                case "cache_creation_input_tokens" -> cacheWrite =
                        cursor.readOptionalInt("anthropic usage", "cache_creation_input_tokens");
                case "cache_read_input_tokens" -> cacheRead =
                        cursor.readOptionalInt("anthropic usage", "cache_read_input_tokens");
                default -> throw ProtocolException.invalidRequest(
                        "anthropic usage contains unknown field '" + field + "'");
            }
        }
        if (!hasInput) {
            throw ProtocolException.invalidRequest("anthropic usage requires field 'input_tokens'");
        }
        if (!hasOutput) {
            throw ProtocolException.invalidRequest("anthropic usage requires field 'output_tokens'");
        }
        return new IrUsage(input, output, cacheRead, cacheWrite, 0, UsageSource.UPSTREAM);
    }

    private static IrUsage readUsage(JsonNode node) {
        JsonFields.requireOnly(node, "anthropic usage", USAGE_FIELDS);
        int input = JsonFields.requireInt(node, "input_tokens", "anthropic usage");
        int output = JsonFields.requireInt(node, "output_tokens", "anthropic usage");
        int cacheWrite = JsonFields.optionalInt(
                node, "cache_creation_input_tokens", "anthropic usage") == null
                ? 0
                : JsonFields.optionalInt(node, "cache_creation_input_tokens", "anthropic usage");
        int cacheRead = JsonFields.optionalInt(
                node, "cache_read_input_tokens", "anthropic usage") == null
                ? 0
                : JsonFields.optionalInt(node, "cache_read_input_tokens", "anthropic usage");
        return new IrUsage(input, output, cacheRead, cacheWrite, 0, UsageSource.UPSTREAM);
    }

    private static void writeMessage(IrMessage message, JsonGenerator out) {
        String role = switch (message.role()) {
            case USER -> "user";
            case ASSISTANT -> "assistant";
            case TOOL -> "user";
            case SYSTEM, DEVELOPER -> throw ProtocolException.invalidRequest(
                    "anthropic system messages must be top-level");
        };
        out.writeStartObject();
        out.writeStringProperty("role", role);
        out.writeArrayPropertyStart("content");
        for (IrContentBlock block : message.content()) {
            writeContentBlock(block, out);
        }
        out.writeEndArray();
        out.writeEndObject();
    }

    private static void writeContentBlock(IrContentBlock block, JsonGenerator out) {
        out.writeStartObject();
        switch (block) {
            case IrContentBlock.TextBlock text -> {
                out.writeStringProperty("type", "text");
                text.jsonText().writePropertyTo("text", out);
            }
            case IrContentBlock.ImageBlock image -> {
                if (image.detail() != null && !"auto".equals(image.detail())) {
                    throw ProtocolException.invalidRequest(
                            "anthropic does not support image detail '" + image.detail() + "'");
                }
                out.writeStringProperty("type", "image");
                out.writeName("source");
                writeImageSource(image.source(), out);
            }
            case IrContentBlock.FileBlock file -> {
                out.writeStringProperty("type", "document");
                out.writeName("source");
                writeDocumentSource(file.source(), out);
                if (file.filename() != null) {
                    out.writeStringProperty("title", file.filename());
                }
            }
            case IrContentBlock.ToolCallBlock toolCall -> {
                out.writeStringProperty("type", "tool_use");
                out.writeStringProperty("id", toolCall.id());
                out.writeStringProperty("name", toolCall.name());
                out.writeName("input");
                out.writeTree(toolCall.arguments());
            }
            case IrContentBlock.ToolResultBlock toolResult -> {
                out.writeStringProperty("type", "tool_result");
                out.writeStringProperty("tool_use_id", toolResult.toolCallId());
                out.writeArrayPropertyStart("content");
                for (IrContentBlock nested : toolResult.content()) {
                    writeContentBlock(nested, out);
                }
                out.writeEndArray();
                if (toolResult.error()) {
                    out.writeBooleanProperty("is_error", true);
                }
            }
            case IrContentBlock.ThinkingBlock thinking -> {
                out.writeStringProperty("type", "thinking");
                out.writeStringProperty("thinking", thinking.thinking());
                if (thinking.replay() instanceof IrThinkingReplay.OpenAiResponses) {
                    throw ProtocolException.invalidRequest(
                            "anthropic cannot replay OpenAI Responses reasoning");
                }
                if (thinking.replay() instanceof IrThinkingReplay.Anthropic replay
                        && replay.signature() != null) {
                    out.writeStringProperty("signature", replay.signature());
                }
            }
            case IrContentBlock.RefusalBlock ignored -> throw ProtocolException.invalidRequest(
                    "anthropic does not support refusal content blocks");
        }
        out.writeEndObject();
    }

    private static void writeImageSource(IrMediaSource source, JsonGenerator out) {
        out.writeStartObject();
        switch (source) {
            case IrMediaSource.Base64 base64 -> {
                out.writeStringProperty("type", "base64");
                out.writeStringProperty("media_type", base64.mediaType());
                out.writeStringProperty("data", base64.data());
            }
            case IrMediaSource.Url url -> {
                out.writeStringProperty("type", "url");
                out.writeStringProperty("url", url.url());
            }
            case IrMediaSource.FileId ignored -> throw ProtocolException.invalidRequest(
                    "anthropic image sources do not support file_id");
        }
        out.writeEndObject();
    }

    private static void writeDocumentSource(IrMediaSource source, JsonGenerator out) {
        out.writeStartObject();
        switch (source) {
            case IrMediaSource.Base64 base64 -> {
                out.writeStringProperty("type",
                        base64.mediaType().startsWith("text/") ? "text" : "base64");
                out.writeStringProperty("media_type", base64.mediaType());
                out.writeStringProperty("data", base64.data());
            }
            case IrMediaSource.Url url -> {
                out.writeStringProperty("type", "url");
                out.writeStringProperty("url", url.url());
            }
            case IrMediaSource.FileId fileId -> {
                out.writeStringProperty("type", "file");
                out.writeStringProperty("file_id", fileId.fileId());
            }
        }
        out.writeEndObject();
    }

    private static void writeTool(IrTool tool, JsonGenerator out) {
        out.writeStartObject();
        out.writeStringProperty("name", tool.name());
        if (tool.description() != null) {
            out.writeStringProperty("description", tool.description());
        }
        out.writeName("input_schema");
        out.writeTree(tool.inputSchema());
        out.writeEndObject();
    }

    private static void writeToolChoice(
            IrToolChoice choice,
            Boolean parallelToolCalls,
            JsonGenerator out
    ) {
        out.writeStartObject();
        switch (choice) {
            case IrToolChoice.Auto ignored -> out.writeStringProperty("type", "auto");
            case IrToolChoice.None ignored -> out.writeStringProperty("type", "none");
            case IrToolChoice.Required ignored -> out.writeStringProperty("type", "any");
            case IrToolChoice.Named named -> {
                out.writeStringProperty("type", "tool");
                out.writeStringProperty("name", named.name());
            }
        }
        if (Boolean.FALSE.equals(parallelToolCalls)) {
            out.writeBooleanProperty("disable_parallel_tool_use", true);
        }
        out.writeEndObject();
    }

    private static JsonNode writeContentBlock(IrContentBlock block) {
        ObjectNode out = JsonSupport.objectNode();
        switch (block) {
            case IrContentBlock.TextBlock text -> {
                out.put("type", "text");
                out.put("text", text.text());
            }
            case IrContentBlock.ImageBlock image -> {
                if (image.detail() != null && !"auto".equals(image.detail())) {
                    throw ProtocolException.invalidRequest(
                            "anthropic does not support image detail '" + image.detail() + "'");
                }
                out.put("type", "image");
                out.set("source", writeImageSource(image.source()));
            }
            case IrContentBlock.FileBlock file -> {
                out.put("type", "document");
                out.set("source", writeDocumentSource(file.source()));
                if (file.filename() != null) {
                    out.put("title", file.filename());
                }
            }
            case IrContentBlock.ToolCallBlock toolCall -> {
                out.put("type", "tool_use");
                out.put("id", toolCall.id());
                out.put("name", toolCall.name());
                out.set("input", toolCall.arguments());
            }
            case IrContentBlock.ToolResultBlock toolResult -> {
                out.put("type", "tool_result");
                out.put("tool_use_id", toolResult.toolCallId());
                ArrayNode content = out.putArray("content");
                for (IrContentBlock nested : toolResult.content()) {
                    content.add(writeContentBlock(nested));
                }
                if (toolResult.error()) {
                    out.put("is_error", true);
                }
            }
            case IrContentBlock.ThinkingBlock thinking -> {
                out.put("type", "thinking");
                out.put("thinking", thinking.thinking());
                if (thinking.replay() instanceof IrThinkingReplay.OpenAiResponses) {
                    throw ProtocolException.invalidRequest(
                            "anthropic cannot replay OpenAI Responses reasoning");
                }
                if (thinking.replay() instanceof IrThinkingReplay.Anthropic replay
                        && replay.signature() != null) {
                    out.put("signature", replay.signature());
                }
            }
            case IrContentBlock.RefusalBlock ignored -> throw ProtocolException.invalidRequest(
                    "anthropic does not support refusal content blocks");
        }
        return out;
    }

    private static JsonNode writeImageSource(IrMediaSource source) {
        ObjectNode out = JsonSupport.objectNode();
        switch (source) {
            case IrMediaSource.Base64 base64 -> {
                out.put("type", "base64");
                out.put("media_type", base64.mediaType());
                out.put("data", base64.data());
            }
            case IrMediaSource.Url url -> {
                out.put("type", "url");
                out.put("url", url.url());
            }
            case IrMediaSource.FileId ignored -> throw ProtocolException.invalidRequest(
                    "anthropic image sources do not support file_id");
        }
        return out;
    }

    private static JsonNode writeDocumentSource(IrMediaSource source) {
        ObjectNode out = JsonSupport.objectNode();
        switch (source) {
            case IrMediaSource.Base64 base64 -> {
                out.put("type", base64.mediaType().startsWith("text/") ? "text" : "base64");
                out.put("media_type", base64.mediaType());
                out.put("data", base64.data());
            }
            case IrMediaSource.Url url -> {
                out.put("type", "url");
                out.put("url", url.url());
            }
            case IrMediaSource.FileId fileId -> {
                out.put("type", "file");
                out.put("file_id", fileId.fileId());
            }
        }
        return out;
    }

    private static ObjectNode writeUsage(IrUsage usage) {
        ObjectNode out = JsonSupport.objectNode();
        out.put("input_tokens", usage == null ? 0 : usage.inputTokens());
        out.put("output_tokens", usage == null ? 0 : usage.outputTokens());
        out.put("cache_creation_input_tokens", usage == null ? 0 : usage.cacheWriteTokens());
        out.put("cache_read_input_tokens", usage == null ? 0 : usage.cacheReadTokens());
        return out;
    }

    private static IrFinishReason mapStopReason(String stopReason) {
        if (stopReason == null) {
            return IrFinishReason.UNKNOWN;
        }
        return switch (stopReason) {
            case "end_turn", "stop_sequence", "pause_turn" -> IrFinishReason.STOP;
            case "max_tokens" -> IrFinishReason.LENGTH;
            case "tool_use" -> IrFinishReason.TOOL_CALLS;
            case "refusal" -> IrFinishReason.REFUSAL;
            default -> IrFinishReason.UNKNOWN;
        };
    }

    private static String mapFinishReason(IrFinishReason finishReason) {
        return switch (finishReason) {
            case STOP -> "end_turn";
            case LENGTH -> "max_tokens";
            case TOOL_CALLS -> "tool_use";
            case CONTENT_FILTER, REFUSAL -> "refusal";
            case ERROR, UNKNOWN -> "end_turn";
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
            case UPSTREAM_ERROR, INTERNAL, CANCELLED -> "api_error";
        };
    }

    private record ToolChoiceResult(IrToolChoice choice, Boolean parallel) {
    }

    private static final int EV_BIT_TYPE = 1 << 0;
    private static final int EV_BIT_INDEX = 1 << 1;
    private static final int EV_BIT_DELTA = 1 << 2;
    private static final int EV_BIT_CONTENT_BLOCK = 1 << 3;
    private static final int EV_BIT_MESSAGE = 1 << 4;
    private static final int EV_BIT_USAGE = 1 << 5;
    private static final int EV_BIT_ERROR = 1 << 6;

    private static final int EV_MASK_PING = EV_BIT_TYPE;
    private static final int EV_MASK_MESSAGE_START = EV_BIT_TYPE | EV_BIT_MESSAGE;
    private static final int EV_MASK_CONTENT_BLOCK_START =
            EV_BIT_TYPE | EV_BIT_INDEX | EV_BIT_CONTENT_BLOCK;
    private static final int EV_MASK_CONTENT_BLOCK_DELTA =
            EV_BIT_TYPE | EV_BIT_INDEX | EV_BIT_DELTA;
    private static final int EV_MASK_CONTENT_BLOCK_STOP = EV_BIT_TYPE | EV_BIT_INDEX;
    private static final int EV_MASK_MESSAGE_DELTA = EV_BIT_TYPE | EV_BIT_DELTA | EV_BIT_USAGE;
    private static final int EV_MASK_ERROR = EV_BIT_TYPE | EV_BIT_ERROR;

    private static final int D_BIT_TYPE = 1 << 0;
    private static final int D_BIT_TEXT = 1 << 1;
    private static final int D_BIT_THINKING = 1 << 2;
    private static final int D_BIT_SIGNATURE = 1 << 3;
    private static final int D_BIT_PARTIAL_JSON = 1 << 4;
    private static final int D_BIT_STOP_REASON = 1 << 5;
    private static final int D_BIT_STOP_SEQUENCE = 1 << 6;

    private static final int D_MASK_TEXT_DELTA = D_BIT_TYPE | D_BIT_TEXT;
    private static final int D_MASK_THINKING_DELTA = D_BIT_TYPE | D_BIT_THINKING;
    private static final int D_MASK_SIGNATURE_DELTA = D_BIT_TYPE | D_BIT_SIGNATURE;
    private static final int D_MASK_INPUT_JSON_DELTA = D_BIT_TYPE | D_BIT_PARTIAL_JSON;
    private static final int D_MASK_MESSAGE_DELTA = D_BIT_STOP_REASON | D_BIT_STOP_SEQUENCE;

    private final class AnthropicStreamReader implements ProtocolStreamReader {

        private String messageId;
        private String model;
        private int inputTokens;
        private int cacheReadTokens;
        private int cacheWriteTokens;
        private IrFinishReason pendingFinishReason;
        private boolean terminal;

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
                        "anthropic stream emitted an event after terminal event");
            }
            if (ProtocolStreamReader.isDoneSentinel(utf8Data, offset, length)) {
                terminal = true;
                sink.accept(new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));
                return;
            }
            try (Utf8JsonCursor cursor = new Utf8JsonCursor(utf8Data, offset, length)) {
                if (cursor.nextToken() == null) {
                    throw ProtocolException.invalidRequest("JSON body must not be empty");
                }
                cursor.requireObject("anthropic stream event");

                int seenFields = 0;
                String type = null;
                boolean hasIndex = false;
                int index = 0;

                // Parsed delta fields (for content_block_delta and message_delta)
                boolean hasDelta = false;
                int deltaMask = 0;
                String deltaType = null;
                String deltaText = null;
                String deltaThinking = null;
                String deltaSignature = null;
                String deltaPartialJson = null;
                String deltaStopReason = null;

                // Parsed content_block fields (for content_block_start)
                boolean hasBlock = false;
                int blockMask = 0;
                String blockType = null;
                String blockId = null;
                String blockName = null;

                // Parsed message fields (for message_start)
                boolean hasMessage = false;
                String msgId = null;
                String msgModel = null;
                IrUsage msgUsage = null;

                // Parsed usage output_tokens (for message_delta)
                int deltaOutputTokens = 0;

                // Parsed error (for error event)
                IrError errorBody = null;

                while (cursor.nextToken() != JsonToken.END_OBJECT) {
                    String field = cursor.currentName();
                    cursor.nextToken();
                    switch (field) {
                        case "type" -> {
                            seenFields |= EV_BIT_TYPE;
                            type = cursor.readRequiredString("anthropic stream event", "type");
                        }
                        case "index" -> {
                            seenFields |= EV_BIT_INDEX;
                            index = cursor.readRequiredInt("anthropic stream event", "index");
                            hasIndex = true;
                        }
                        case "delta" -> {
                            seenFields |= EV_BIT_DELTA;
                            if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                                throw ProtocolException.invalidRequest(
                                        "anthropic stream event requires field 'delta'");
                            }
                            cursor.requireObject("anthropic stream delta");
                            hasDelta = true;
                            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                String df = cursor.currentName();
                                cursor.nextToken();
                                switch (df) {
                                    case "type" -> {
                                        deltaMask |= D_BIT_TYPE;
                                        deltaType = cursor.readRequiredString(
                                                "anthropic content_block_delta delta", "type");
                                    }
                                    case "text" -> {
                                        deltaMask |= D_BIT_TEXT;
                                        deltaText = cursor.readRequiredString(
                                                "anthropic text_delta", "text");
                                    }
                                    case "thinking" -> {
                                        deltaMask |= D_BIT_THINKING;
                                        deltaThinking = cursor.readRequiredString(
                                                "anthropic thinking_delta", "thinking");
                                    }
                                    case "signature" -> {
                                        deltaMask |= D_BIT_SIGNATURE;
                                        deltaSignature = cursor.readRequiredString(
                                                "anthropic signature_delta", "signature");
                                    }
                                    case "partial_json" -> {
                                        deltaMask |= D_BIT_PARTIAL_JSON;
                                        deltaPartialJson = cursor.readRequiredString(
                                                "anthropic input_json_delta", "partial_json");
                                    }
                                    case "stop_reason" -> {
                                        deltaMask |= D_BIT_STOP_REASON;
                                        deltaStopReason = cursor.readOptionalString(
                                                "anthropic message_delta delta", "stop_reason");
                                    }
                                    case "stop_sequence" -> {
                                        deltaMask |= D_BIT_STOP_SEQUENCE;
                                        cursor.skipValue();
                                    }
                                    default -> throw ProtocolException.invalidRequest(
                                            "anthropic stream delta contains unknown field '"
                                                    + df + "'");
                                }
                            }
                        }
                        case "content_block" -> {
                            seenFields |= EV_BIT_CONTENT_BLOCK;
                            if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                                throw ProtocolException.invalidRequest(
                                        "anthropic content_block_start requires field 'content_block'");
                            }
                            cursor.requireObject("anthropic content_block_start block");
                            hasBlock = true;
                            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                String bf = cursor.currentName();
                                cursor.nextToken();
                                switch (bf) {
                                    case "type" -> {
                                        blockMask |= BIT_TYPE;
                                        blockType = cursor.readRequiredString(
                                                "anthropic content_block_start block", "type");
                                    }
                                    case "text" -> {
                                        blockMask |= BIT_TEXT;
                                        cursor.skipValue();
                                    }
                                    case "id" -> {
                                        blockMask |= BIT_ID;
                                        blockId = cursor.readRequiredString(
                                                "anthropic tool_use block", "id");
                                    }
                                    case "name" -> {
                                        blockMask |= BIT_NAME;
                                        blockName = cursor.readRequiredString(
                                                "anthropic tool_use block", "name");
                                    }
                                    case "input" -> {
                                        blockMask |= BIT_INPUT;
                                        cursor.skipValue();
                                    }
                                    case "thinking" -> {
                                        blockMask |= BIT_THINKING;
                                        cursor.skipValue();
                                    }
                                    case "signature" -> {
                                        blockMask |= BIT_SIGNATURE;
                                        cursor.skipValue();
                                    }
                                    case "source" -> {
                                        blockMask |= BIT_SOURCE;
                                        cursor.skipValue();
                                    }
                                    default -> throw ProtocolException.invalidRequest(
                                            "anthropic content_block_start block contains unknown field '"
                                                    + bf + "'");
                                }
                            }
                        }
                        case "message" -> {
                            seenFields |= EV_BIT_MESSAGE;
                            if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                                throw ProtocolException.invalidRequest(
                                        "anthropic message_start requires field 'message'");
                            }
                            cursor.requireObject("anthropic message_start message");
                            hasMessage = true;
                            boolean hasContent = false;
                            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                String mf = cursor.currentName();
                                cursor.nextToken();
                                switch (mf) {
                                    case "id" -> msgId = cursor.readRequiredString(
                                            "anthropic message_start message", "id");
                                    case "model" -> msgModel = cursor.readRequiredString(
                                            "anthropic message_start message", "model");
                                    case "content" -> {
                                        cursor.requireArray(
                                                "anthropic message_start message", "content");
                                        cursor.skipValue();
                                        hasContent = true;
                                    }
                                    case "usage" -> msgUsage = readUsage(cursor);
                                    case "type", "role", "stop_reason", "stop_sequence" ->
                                            cursor.skipValue();
                                    default -> throw ProtocolException.invalidRequest(
                                            "anthropic message_start message contains unknown field '"
                                                    + mf + "'");
                                }
                            }
                            if (msgId == null) {
                                throw ProtocolException.invalidRequest(
                                        "anthropic message_start message requires field 'id'");
                            }
                            if (msgModel == null) {
                                throw ProtocolException.invalidRequest(
                                        "anthropic message_start message requires field 'model'");
                            }
                            if (!hasContent) {
                                throw ProtocolException.invalidRequest(
                                        "anthropic message_start message requires field 'content'");
                            }
                        }
                        case "usage" -> {
                            seenFields |= EV_BIT_USAGE;
                            cursor.requireObject("anthropic message_delta usage");
                            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                String uf = cursor.currentName();
                                cursor.nextToken();
                                if ("output_tokens".equals(uf)) {
                                    deltaOutputTokens = cursor.readOptionalInt(
                                            "anthropic message_delta usage", "output_tokens");
                                } else {
                                    throw ProtocolException.invalidRequest(
                                            "anthropic message_delta usage contains unknown field '"
                                                    + uf + "'");
                                }
                            }
                        }
                        case "error" -> {
                            seenFields |= EV_BIT_ERROR;
                            errorBody = readErrorBody(cursor);
                        }
                        default -> throw ProtocolException.invalidRequest(
                                "anthropic stream event contains unknown field '" + field + "'");
                    }
                }

                if (type == null) {
                    throw ProtocolException.invalidRequest(
                            "anthropic stream event requires field 'type'");
                }

                switch (type) {
                    case "ping" -> requireMask(seenFields, EV_MASK_PING, "anthropic ping");
                    case "message_start" -> {
                        requireMask(seenFields, EV_MASK_MESSAGE_START, "anthropic message_start");
                        if (!hasMessage) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic message_start requires field 'message'");
                        }
                        messageId = msgId;
                        model = msgModel;
                        if (msgUsage != null) {
                            inputTokens = msgUsage.inputTokens();
                            cacheReadTokens = msgUsage.cacheReadTokens();
                            cacheWriteTokens = msgUsage.cacheWriteTokens();
                        }
                        sink.accept(new IrStreamEvent.ResponseStart(messageId, model, 0));
                        sink.accept(new IrStreamEvent.MessageStart(messageId, IrRole.ASSISTANT));
                    }
                    case "content_block_start" -> {
                        requireMask(seenFields, EV_MASK_CONTENT_BLOCK_START,
                                "anthropic content_block_start");
                        if (!hasIndex) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic content_block_start requires field 'index'");
                        }
                        if (!hasBlock) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic content_block_start requires field 'content_block'");
                        }
                        if (blockType == null) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic content_block_start block requires field 'type'");
                        }
                        switch (blockType) {
                            case "text" -> {
                                requireMask(blockMask, MASK_TEXT_BLOCK, "anthropic text block");
                                sink.accept(new IrStreamEvent.ContentBlockStart(index, TEXT));
                            }
                            case "tool_use" -> {
                                requireMask(blockMask, MASK_TOOL_USE_BLOCK,
                                        "anthropic tool_use block");
                                if (blockId == null) {
                                    throw ProtocolException.invalidRequest(
                                            "anthropic tool_use block requires field 'id'");
                                }
                                if (blockName == null) {
                                    throw ProtocolException.invalidRequest(
                                            "anthropic tool_use block requires field 'name'");
                                }
                                sink.accept(new IrStreamEvent.ContentBlockStart(
                                        index, TOOL_CALL, blockId, blockName));
                            }
                            case "thinking" -> {
                                requireMask(blockMask, MASK_THINKING_BLOCK,
                                        "anthropic thinking block");
                                sink.accept(new IrStreamEvent.ContentBlockStart(
                                        index, THINKING, null, null,
                                        new IrThinkingReplay.Anthropic(null)));
                            }
                            case "image" -> {
                                requireMask(blockMask, MASK_IMAGE_BLOCK, "anthropic image block");
                                sink.accept(new IrStreamEvent.ContentBlockStart(index, IMAGE));
                            }
                            default -> throw ProtocolException.invalidRequest(
                                    "anthropic content_block_start has unsupported type '"
                                            + blockType + "'");
                        }
                    }
                    case "content_block_delta" -> {
                        requireMask(seenFields, EV_MASK_CONTENT_BLOCK_DELTA,
                                "anthropic content_block_delta");
                        if (!hasIndex) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic content_block_delta requires field 'index'");
                        }
                        if (!hasDelta) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic content_block_delta requires field 'delta'");
                        }
                        if (deltaType == null) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic content_block_delta delta requires field 'type'");
                        }
                        switch (deltaType) {
                            case "text_delta" -> {
                                requireMask(deltaMask, D_MASK_TEXT_DELTA, "anthropic text_delta");
                                if (deltaText == null) {
                                    throw ProtocolException.invalidRequest(
                                            "anthropic text_delta requires field 'text'");
                                }
                                sink.accept(new IrStreamEvent.ContentBlockDelta(
                                        index, TEXT, deltaText));
                            }
                            case "thinking_delta" -> {
                                requireMask(deltaMask, D_MASK_THINKING_DELTA,
                                        "anthropic thinking_delta");
                                if (deltaThinking == null) {
                                    throw ProtocolException.invalidRequest(
                                            "anthropic thinking_delta requires field 'thinking'");
                                }
                                sink.accept(new IrStreamEvent.ContentBlockDelta(
                                        index, THINKING, deltaThinking));
                            }
                            case "signature_delta" -> {
                                requireMask(deltaMask, D_MASK_SIGNATURE_DELTA,
                                        "anthropic signature_delta");
                                if (deltaSignature == null) {
                                    throw ProtocolException.invalidRequest(
                                            "anthropic signature_delta requires field 'signature'");
                                }
                                sink.accept(new IrStreamEvent.ThinkingSignatureDelta(
                                        index, deltaSignature));
                            }
                            case "input_json_delta" -> {
                                requireMask(deltaMask, D_MASK_INPUT_JSON_DELTA,
                                        "anthropic input_json_delta");
                                if (deltaPartialJson == null) {
                                    throw ProtocolException.invalidRequest(
                                            "anthropic input_json_delta requires field 'partial_json'");
                                }
                                sink.accept(new IrStreamEvent.ToolInputDelta(
                                        index, deltaPartialJson));
                            }
                            default -> throw ProtocolException.invalidRequest(
                                    "anthropic content_block_delta has unsupported delta type '"
                                            + deltaType + "'");
                        }
                    }
                    case "content_block_stop" -> {
                        requireMask(seenFields, EV_MASK_CONTENT_BLOCK_STOP,
                                "anthropic content_block_stop");
                        if (!hasIndex) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic content_block_stop requires field 'index'");
                        }
                        sink.accept(new IrStreamEvent.ContentBlockStop(index));
                    }
                    case "message_delta" -> {
                        requireMask(seenFields, EV_MASK_MESSAGE_DELTA, "anthropic message_delta");
                        if (!hasDelta) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic message_delta requires field 'delta'");
                        }
                        requireMask(deltaMask, D_MASK_MESSAGE_DELTA,
                                "anthropic message_delta delta");
                        pendingFinishReason = mapStopReason(deltaStopReason);
                        IrUsage usage = new IrUsage(
                                inputTokens, deltaOutputTokens, cacheReadTokens, cacheWriteTokens,
                                0, UsageSource.UPSTREAM);
                        sink.accept(new IrStreamEvent.UsageEvent(usage));
                    }
                    case "message_stop" -> {
                        requireMask(seenFields, EV_MASK_PING, "anthropic message_stop");
                        if (!terminal) {
                            terminal = true;
                            sink.accept(new IrStreamEvent.ResponseCompleted(
                                    pendingFinishReason == null
                                            ? IrFinishReason.STOP
                                            : pendingFinishReason));
                        }
                    }
                    case "error" -> {
                        requireMask(seenFields, EV_MASK_ERROR, "anthropic error");
                        if (errorBody == null) {
                            throw ProtocolException.invalidRequest(
                                    "anthropic error requires field 'error'");
                        }
                        terminal = true;
                        sink.accept(new IrStreamEvent.ErrorEvent(errorBody));
                    }
                    default -> throw ProtocolException.invalidRequest(
                            "anthropic stream has unsupported event type '" + type + "'");
                }
            }
        }

        private IrError readErrorBody(Utf8JsonCursor cursor) {
            if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                throw ProtocolException.invalidRequest("anthropic error requires field 'error'");
            }
            cursor.requireObject("anthropic error body");
            String errorType = null;
            String message = null;
            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String ef = cursor.currentName();
                cursor.nextToken();
                switch (ef) {
                    case "type" -> errorType = cursor.readRequiredString(
                            "anthropic error body", "type");
                    case "message" -> message = cursor.readRequiredString(
                            "anthropic error body", "message");
                    default -> throw ProtocolException.invalidRequest(
                            "anthropic error body contains unknown field '" + ef + "'");
                }
            }
            if (errorType == null) {
                throw ProtocolException.invalidRequest(
                        "anthropic error body requires field 'type'");
            }
            if (message == null) {
                throw ProtocolException.invalidRequest(
                        "anthropic error body requires field 'message'");
            }
            IrErrorType mapped = switch (errorType) {
                case "invalid_request_error", "request_too_large" -> IrErrorType.INVALID_REQUEST;
                case "authentication_error" -> IrErrorType.AUTHENTICATION;
                case "permission_error" -> IrErrorType.PERMISSION;
                case "not_found_error" -> IrErrorType.NOT_FOUND;
                case "rate_limit_error" -> IrErrorType.RATE_LIMIT;
                case "timeout_error" -> IrErrorType.TIMEOUT;
                case "overloaded_error" -> IrErrorType.OVERLOADED;
                case "api_error" -> IrErrorType.UPSTREAM_ERROR;
                default -> IrErrorType.UPSTREAM_ERROR;
            };
            boolean retryable = mapped == IrErrorType.RATE_LIMIT
                    || mapped == IrErrorType.TIMEOUT
                    || mapped == IrErrorType.OVERLOADED;
            return new IrError(mapped, errorType, message, retryable, null);
        }

        private static void requireMask(int seen, int allowed, String context) {
            if ((seen & ~allowed) != 0) {
                throw ProtocolException.invalidRequest(context + " contains unknown field");
            }
        }
    }

    private static final byte[] SSE_MESSAGE_START =
            SseFrameWriter.eventDataPrefix("message_start");
    private static final byte[] SSE_CONTENT_BLOCK_START =
            SseFrameWriter.eventDataPrefix("content_block_start");
    private static final byte[] SSE_CONTENT_BLOCK_DELTA =
            SseFrameWriter.eventDataPrefix("content_block_delta");
    private static final byte[] SSE_CONTENT_BLOCK_STOP =
            SseFrameWriter.eventDataPrefix("content_block_stop");
    private static final byte[] SSE_MESSAGE_DELTA =
            SseFrameWriter.eventDataPrefix("message_delta");
    private static final byte[] SSE_MESSAGE_STOP_FRAME =
            "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
                    .getBytes(StandardCharsets.UTF_8);
    private static final byte[] SSE_ERROR =
            SseFrameWriter.eventDataPrefix("error");

    private final class AnthropicStreamWriter implements ProtocolStreamWriter {

        private boolean terminal;
        private IrUsage usage;

        private AnthropicStreamWriter() {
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
                        "anthropic writer received an event after terminal event");
            }
            switch (event) {
                case IrStreamEvent.ResponseStart start -> writeMessageStart(start, sseOut);
                case IrStreamEvent.MessageStart ignored -> {
                }
                case IrStreamEvent.ContentBlockStart start -> writeContentBlockStart(start, sseOut);
                case IrStreamEvent.ContentBlockDelta delta -> writeContentBlockDelta(delta, sseOut);
                case IrStreamEvent.ContentBlockStop stop -> SseFrameWriter.writeJsonEvent(
                        sseOut, SSE_CONTENT_BLOCK_STOP, gen -> {
                            gen.writeStartObject();
                            gen.writeStringProperty("type", "content_block_stop");
                            gen.writeNumberProperty("index", stop.index());
                            gen.writeEndObject();
                        });
                case IrStreamEvent.ToolInputDelta delta -> SseFrameWriter.writeJsonEvent(
                        sseOut, SSE_CONTENT_BLOCK_DELTA, gen -> {
                            gen.writeStartObject();
                            gen.writeStringProperty("type", "content_block_delta");
                            gen.writeNumberProperty("index", delta.index());
                            gen.writeObjectPropertyStart("delta");
                            gen.writeStringProperty("type", "input_json_delta");
                            gen.writeStringProperty("partial_json", delta.partialJson());
                            gen.writeEndObject();
                            gen.writeEndObject();
                        });
                case IrStreamEvent.ThinkingSignatureDelta delta -> SseFrameWriter.writeJsonEvent(
                        sseOut, SSE_CONTENT_BLOCK_DELTA, gen -> {
                            gen.writeStartObject();
                            gen.writeStringProperty("type", "content_block_delta");
                            gen.writeNumberProperty("index", delta.index());
                            gen.writeObjectPropertyStart("delta");
                            gen.writeStringProperty("type", "signature_delta");
                            gen.writeStringProperty("signature", delta.signature());
                            gen.writeEndObject();
                            gen.writeEndObject();
                        });
                case IrStreamEvent.ThinkingBlockCompleted completed -> {
                    if (!(completed.block().replay() instanceof IrThinkingReplay.Anthropic)) {
                        throw ProtocolException.invalidRequest(
                                "anthropic cannot replay foreign thinking data");
                    }
                }
                case IrStreamEvent.UsageEvent usageEvent -> usage = usageEvent.usage();
                case IrStreamEvent.ResponseCompleted completed -> writeCompleted(completed, sseOut);
                case IrStreamEvent.ErrorEvent error -> writeError(error, sseOut);
            }
        }

        private void writeMessageStart(IrStreamEvent.ResponseStart start, OutputStream sseOut) {
            SseFrameWriter.writeJsonEvent(sseOut, SSE_MESSAGE_START, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "message_start");
                gen.writeObjectPropertyStart("message");
                gen.writeStringProperty("id", start.id());
                gen.writeStringProperty("type", "message");
                gen.writeStringProperty("role", "assistant");
                gen.writeStringProperty("model", start.model());
                gen.writeArrayPropertyStart("content");
                gen.writeEndArray();
                gen.writeNullProperty("stop_reason");
                gen.writeNullProperty("stop_sequence");
                gen.writeObjectPropertyStart("usage");
                gen.writeNumberProperty("input_tokens", 0);
                gen.writeNumberProperty("output_tokens", 0);
                gen.writeEndObject();
                gen.writeEndObject();
                gen.writeEndObject();
            });
        }

        private void writeContentBlockStart(
                IrStreamEvent.ContentBlockStart start,
                OutputStream sseOut
        ) {
            if (start.thinkingReplay() != null
                    && !(start.thinkingReplay() instanceof IrThinkingReplay.Anthropic)) {
                throw ProtocolException.invalidRequest(
                        "anthropic cannot replay foreign thinking data");
            }
            switch (start.type()) {
                case TEXT, THINKING, TOOL_CALL -> {
                }
                default -> throw ProtocolException.invalidRequest(
                        "anthropic output does not support " + start.type());
            }
            SseFrameWriter.writeJsonEvent(sseOut, SSE_CONTENT_BLOCK_START, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "content_block_start");
                gen.writeNumberProperty("index", start.index());
                gen.writeObjectPropertyStart("content_block");
                switch (start.type()) {
                    case TEXT -> {
                        gen.writeStringProperty("type", "text");
                        gen.writeStringProperty("text", "");
                    }
                    case THINKING -> {
                        gen.writeStringProperty("type", "thinking");
                        gen.writeStringProperty("thinking", "");
                    }
                    case TOOL_CALL -> {
                        gen.writeStringProperty("type", "tool_use");
                        gen.writeStringProperty("id", start.id());
                        gen.writeStringProperty("name", start.name());
                        gen.writeObjectPropertyStart("input");
                        gen.writeEndObject();
                    }
                    default -> throw ProtocolException.invalidRequest(
                            "anthropic output does not support " + start.type());
                }
                gen.writeEndObject();
                gen.writeEndObject();
            });
        }

        private void writeContentBlockDelta(
                IrStreamEvent.ContentBlockDelta delta,
                OutputStream sseOut
        ) {
            switch (delta.type()) {
                case TEXT -> SseFrameWriter.writeJsonEvent(sseOut, SSE_CONTENT_BLOCK_DELTA, gen -> {
                    gen.writeStartObject();
                    gen.writeStringProperty("type", "content_block_delta");
                    gen.writeNumberProperty("index", delta.index());
                    gen.writeObjectPropertyStart("delta");
                    gen.writeStringProperty("type", "text_delta");
                    gen.writeStringProperty("text", delta.delta());
                    gen.writeEndObject();
                    gen.writeEndObject();
                });
                case THINKING -> SseFrameWriter.writeJsonEvent(sseOut, SSE_CONTENT_BLOCK_DELTA, gen -> {
                    gen.writeStartObject();
                    gen.writeStringProperty("type", "content_block_delta");
                    gen.writeNumberProperty("index", delta.index());
                    gen.writeObjectPropertyStart("delta");
                    gen.writeStringProperty("type", "thinking_delta");
                    gen.writeStringProperty("thinking", delta.delta());
                    gen.writeEndObject();
                    gen.writeEndObject();
                });
                default -> throw ProtocolException.invalidRequest(
                        "anthropic output does not support " + delta.type() + " deltas");
            }
        }

        private void writeCompleted(IrStreamEvent.ResponseCompleted completed, OutputStream sseOut) {
            terminal = true;
            String stopReason = mapFinishReason(completed.finishReason());
            int outputTokens = usage == null ? 0 : usage.outputTokens();
            SseFrameWriter.writeJsonEvent(sseOut, SSE_MESSAGE_DELTA, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "message_delta");
                gen.writeObjectPropertyStart("delta");
                gen.writeStringProperty("stop_reason", stopReason);
                gen.writeNullProperty("stop_sequence");
                gen.writeEndObject();
                gen.writeObjectPropertyStart("usage");
                gen.writeNumberProperty("output_tokens", outputTokens);
                gen.writeEndObject();
                gen.writeEndObject();
            });
            try {
                sseOut.write(SSE_MESSAGE_STOP_FRAME);
            } catch (IOException e) {
                throw ProtocolException.internal("failed to write SSE message_stop frame", e);
            }
        }

        private void writeError(IrStreamEvent.ErrorEvent error, OutputStream sseOut) {
            terminal = true;
            SseFrameWriter.writeJsonEvent(sseOut, SSE_ERROR, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "error");
                gen.writeObjectPropertyStart("error");
                gen.writeStringProperty("type", mapErrorType(error.error().type()));
                gen.writeStringProperty("message", error.error().message());
                gen.writeEndObject();
                gen.writeEndObject();
            });
        }
    }
}
