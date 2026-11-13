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
import app.maltese.hyperllm.protocol.sse.SseEvent;
import tools.jackson.core.JsonGenerator;
import tools.jackson.core.JsonToken;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

import java.util.ArrayList;
import java.util.List;
import java.util.Set;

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

    private final class AnthropicStreamReader implements ProtocolStreamReader {

        private String messageId;
        private String model;
        private int inputTokens;
        private int cacheReadTokens;
        private int cacheWriteTokens;
        private IrFinishReason pendingFinishReason;
        private boolean terminal;

        @Override
        public List<IrStreamEvent> read(SseEvent event) {
            if (event == null) {
                throw new IllegalArgumentException("event must not be null");
            }
            if (terminal) {
                throw ProtocolException.invalidRequest(
                        "anthropic stream emitted an event after terminal event");
            }
            if ("[DONE]".equals(event.data())) {
                terminal = true;
                return List.of(new IrStreamEvent.ResponseCompleted(IrFinishReason.STOP));
            }
            JsonNode node = JsonSupport.parse(event.data());
            JsonFields.requireObject(node, "anthropic stream event");
            String type = JsonFields.requireString(node, "type", "anthropic stream event");
            return switch (type) {
                case "ping" -> {
                    JsonFields.requireOnly(node, "anthropic ping", PING_FIELDS);
                    yield List.of();
                }
                case "message_start" -> readMessageStart(node);
                case "content_block_start" -> readContentBlockStart(node);
                case "content_block_delta" -> readContentBlockDelta(node);
                case "content_block_stop" -> readContentBlockStop(node);
                case "message_delta" -> readMessageDelta(node);
                case "message_stop" -> readMessageStop(node);
                case "error" -> readErrorEvent(node);
                default -> throw ProtocolException.invalidRequest(
                        "anthropic stream has unsupported event type '" + type + "'");
            };
        }

        private List<IrStreamEvent> readMessageStart(JsonNode node) {
            JsonFields.requireOnly(node, "anthropic message_start", MESSAGE_START_FIELDS);
            JsonNode message = JsonFields.requireField(
                    node, "message", "anthropic message_start");
            JsonFields.requireOnly(message, "anthropic message_start message", RESPONSE_FIELDS);
            messageId = JsonFields.requireString(
                    message, "id", "anthropic message_start message");
            model = JsonFields.requireString(
                    message, "model", "anthropic message_start message");
            JsonFields.requireArray(message, "content", "anthropic message_start message");
            if (message.has("usage")) {
                IrUsage usage = readUsage(message.get("usage"));
                inputTokens = usage.inputTokens();
                cacheReadTokens = usage.cacheReadTokens();
                cacheWriteTokens = usage.cacheWriteTokens();
            }
            return List.of(
                    new IrStreamEvent.ResponseStart(messageId, model, 0),
                    new IrStreamEvent.MessageStart(messageId, IrRole.ASSISTANT));
        }

        private List<IrStreamEvent> readContentBlockStart(JsonNode node) {
            JsonFields.requireOnly(node, "anthropic content_block_start",
                    CONTENT_BLOCK_START_FIELDS);
            int index = JsonFields.requireInt(
                    node, "index", "anthropic content_block_start");
            JsonNode block = JsonFields.requireField(
                    node, "content_block", "anthropic content_block_start");
            JsonFields.requireObject(block, "anthropic content_block_start block");
            String blockType = JsonFields.requireString(
                    block, "type", "anthropic content_block_start block");
            IrStreamEvent event = switch (blockType) {
                case "text" -> {
                    JsonFields.requireOnly(block, "anthropic text block", TEXT_BLOCK_FIELDS);
                    yield new IrStreamEvent.ContentBlockStart(index, TEXT);
                }
                case "tool_use" -> {
                    JsonFields.requireOnly(block, "anthropic tool_use block", TOOL_USE_FIELDS);
                    yield new IrStreamEvent.ContentBlockStart(
                            index,
                            TOOL_CALL,
                            JsonFields.requireString(
                                    block, "id", "anthropic tool_use block"),
                            JsonFields.requireString(
                                    block, "name", "anthropic tool_use block"));
                }
                case "thinking" -> {
                    JsonFields.requireOnly(block, "anthropic thinking block",
                            THINKING_BLOCK_FIELDS);
                    yield new IrStreamEvent.ContentBlockStart(index, THINKING, null, null,
                            new IrThinkingReplay.Anthropic(null));
                }
                case "image" -> {
                    JsonFields.requireOnly(block, "anthropic image block",
                            IMAGE_BLOCK_FIELDS);
                    yield new IrStreamEvent.ContentBlockStart(index, IMAGE);
                }
                default -> throw ProtocolException.invalidRequest(
                        "anthropic content_block_start has unsupported type '"
                                + blockType + "'");
            };
            return List.of(event);
        }

        private List<IrStreamEvent> readContentBlockDelta(JsonNode node) {
            JsonFields.requireOnly(node, "anthropic content_block_delta",
                    CONTENT_BLOCK_DELTA_FIELDS);
            int index = JsonFields.requireInt(
                    node, "index", "anthropic content_block_delta");
            JsonNode delta = JsonFields.requireField(
                    node, "delta", "anthropic content_block_delta");
            JsonFields.requireObject(delta, "anthropic content_block_delta delta");
            String deltaType = JsonFields.requireString(
                    delta, "type", "anthropic content_block_delta delta");
            IrStreamEvent event = switch (deltaType) {
                case "text_delta" -> {
                    JsonFields.requireOnly(delta, "anthropic text_delta",
                            Set.of("type", "text"));
                    yield new IrStreamEvent.ContentBlockDelta(
                            index, TEXT,
                            JsonFields.requireString(
                                    delta, "text", "anthropic text_delta"));
                }
                case "thinking_delta" -> {
                    JsonFields.requireOnly(delta, "anthropic thinking_delta",
                            Set.of("type", "thinking"));
                    yield new IrStreamEvent.ContentBlockDelta(
                            index, THINKING,
                            JsonFields.requireString(
                                    delta, "thinking", "anthropic thinking_delta"));
                }
                case "signature_delta" -> {
                    JsonFields.requireOnly(delta, "anthropic signature_delta",
                            Set.of("type", "signature"));
                    yield new IrStreamEvent.ThinkingSignatureDelta(
                            index,
                            JsonFields.requireString(
                                    delta, "signature", "anthropic signature_delta"));
                }
                case "input_json_delta" -> {
                    JsonFields.requireOnly(delta, "anthropic input_json_delta",
                            Set.of("type", "partial_json"));
                    yield new IrStreamEvent.ToolInputDelta(
                            index,
                            JsonFields.requireString(
                                    delta, "partial_json", "anthropic input_json_delta"));
                }
                default -> throw ProtocolException.invalidRequest(
                        "anthropic content_block_delta has unsupported delta type '"
                                + deltaType + "'");
            };
            return List.of(event);
        }

        private List<IrStreamEvent> readContentBlockStop(JsonNode node) {
            JsonFields.requireOnly(node, "anthropic content_block_stop",
                    CONTENT_BLOCK_STOP_FIELDS);
            int index = JsonFields.requireInt(
                    node, "index", "anthropic content_block_stop");
            return List.of(new IrStreamEvent.ContentBlockStop(index));
        }

        private List<IrStreamEvent> readMessageDelta(JsonNode node) {
            JsonFields.requireOnly(node, "anthropic message_delta", MESSAGE_DELTA_FIELDS);
            JsonNode delta = JsonFields.requireField(
                    node, "delta", "anthropic message_delta");
            JsonFields.requireOnly(delta, "anthropic message_delta delta",
                    Set.of("stop_reason", "stop_sequence"));
            String stopReason = JsonFields.optionalString(
                    delta, "stop_reason", "anthropic message_delta delta");
            int outputTokens = 0;
            if (node.has("usage")) {
                JsonNode usage = node.get("usage");
                JsonFields.requireOnly(usage, "anthropic message_delta usage",
                        Set.of("output_tokens"));
                outputTokens = JsonFields.optionalInt(
                        usage, "output_tokens", "anthropic message_delta usage") == null
                        ? 0
                        : JsonFields.optionalInt(
                        usage, "output_tokens", "anthropic message_delta usage");
            }
            pendingFinishReason = mapStopReason(stopReason);
            IrUsage usage = new IrUsage(
                    inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens, 0,
                    UsageSource.UPSTREAM);
            return List.of(new IrStreamEvent.UsageEvent(usage));
        }

        private List<IrStreamEvent> readMessageStop(JsonNode node) {
            JsonFields.requireOnly(node, "anthropic message_stop", PING_FIELDS);
            if (terminal) {
                return List.of();
            }
            terminal = true;
            return List.of(new IrStreamEvent.ResponseCompleted(
                    pendingFinishReason == null ? IrFinishReason.STOP : pendingFinishReason));
        }

        private List<IrStreamEvent> readErrorEvent(JsonNode node) {
            terminal = true;
            return List.of(new IrStreamEvent.ErrorEvent(readError(node)));
        }
    }

    private final class AnthropicStreamWriter implements ProtocolStreamWriter {

        private boolean terminal;
        private IrUsage usage;

        private AnthropicStreamWriter() {
        }

        @Override
        public List<SseEvent> write(IrStreamEvent event) {
            if (event == null) {
                throw new IllegalArgumentException("event must not be null");
            }
            if (terminal) {
                throw ProtocolException.invalidRequest(
                        "anthropic writer received an event after terminal event");
            }
            return switch (event) {
                case IrStreamEvent.ResponseStart start -> writeMessageStart(start);
                case IrStreamEvent.MessageStart ignored -> List.of();
                case IrStreamEvent.ContentBlockStart start -> writeContentBlockStart(start);
                case IrStreamEvent.ContentBlockDelta delta -> writeContentBlockDelta(delta);
                case IrStreamEvent.ContentBlockStop stop -> List.of(sse(
                        "content_block_stop",
                        object("type", "content_block_stop")
                                .put("index", stop.index())));
                case IrStreamEvent.ToolInputDelta delta -> List.of(sse(
                        "content_block_delta",
                        object("type", "content_block_delta")
                                .put("index", delta.index())
                                .set("delta", object("type", "input_json_delta")
                                        .put("partial_json", delta.partialJson()))));
                case IrStreamEvent.ThinkingSignatureDelta delta -> List.of(sse(
                        "content_block_delta",
                        object("type", "content_block_delta")
                                .put("index", delta.index())
                                .set("delta", object("type", "signature_delta")
                                        .put("signature", delta.signature()))));
                case IrStreamEvent.ThinkingBlockCompleted completed -> {
                    if (!(completed.block().replay() instanceof IrThinkingReplay.Anthropic)) {
                        throw ProtocolException.invalidRequest("anthropic cannot replay foreign thinking data");
                    }
                    yield List.of();
                }
                case IrStreamEvent.UsageEvent usageEvent -> {
                    usage = usageEvent.usage();
                    yield List.of();
                }
                case IrStreamEvent.ResponseCompleted completed -> writeCompleted(completed);
                case IrStreamEvent.ErrorEvent error -> writeError(error);
            };
        }

        private List<SseEvent> writeMessageStart(IrStreamEvent.ResponseStart start) {
            ObjectNode message = object("id", start.id())
                    .put("type", "message")
                    .put("role", "assistant")
                    .put("model", start.model());
            message.putArray("content");
            message.putNull("stop_reason");
            message.putNull("stop_sequence");
            message.set("usage", object("input_tokens", 0).put("output_tokens", 0));
            ObjectNode event = object("type", "message_start");
            event.set("message", message);
            return List.of(sse("message_start", event));
        }

        private List<SseEvent> writeContentBlockStart(IrStreamEvent.ContentBlockStart start) {
            if (start.thinkingReplay() != null
                    && !(start.thinkingReplay() instanceof IrThinkingReplay.Anthropic)) {
                throw ProtocolException.invalidRequest("anthropic cannot replay foreign thinking data");
            }
            ObjectNode block = switch (start.type()) {
                case TEXT -> object("type", "text").put("text", "");
                case THINKING -> object("type", "thinking")
                        .put("thinking", "");
                case TOOL_CALL -> object("type", "tool_use")
                        .put("id", start.id())
                        .put("name", start.name())
                        .set("input", JsonSupport.objectNode());
                default -> throw ProtocolException.invalidRequest(
                        "anthropic output does not support " + start.type());
            };
            ObjectNode event = object("type", "content_block_start")
                    .put("index", start.index());
            event.set("content_block", block);
            return List.of(sse("content_block_start", event));
        }

        private List<SseEvent> writeContentBlockDelta(IrStreamEvent.ContentBlockDelta delta) {
            ObjectNode deltaNode = switch (delta.type()) {
                case TEXT -> object("type", "text_delta").put("text", delta.delta());
                case THINKING -> object("type", "thinking_delta")
                        .put("thinking", delta.delta());
                default -> throw ProtocolException.invalidRequest(
                        "anthropic output does not support " + delta.type() + " deltas");
            };
            ObjectNode event = object("type", "content_block_delta")
                    .put("index", delta.index());
            event.set("delta", deltaNode);
            return List.of(sse("content_block_delta", event));
        }

        private List<SseEvent> writeCompleted(IrStreamEvent.ResponseCompleted completed) {
            terminal = true;
            ObjectNode delta = object("type", "message_delta");
            ObjectNode deltaBody = object("stop_reason", mapFinishReason(completed.finishReason()));
            deltaBody.putNull("stop_sequence");
            delta.set("delta", deltaBody);
            delta.set("usage", object("output_tokens",
                    usage == null ? 0 : usage.outputTokens()));
            return List.of(
                    sse("message_delta", delta),
                    sse("message_stop", object("type", "message_stop")));
        }

        private List<SseEvent> writeError(IrStreamEvent.ErrorEvent error) {
            terminal = true;
            ObjectNode body = object("type", mapErrorType(error.error().type()))
                    .put("message", error.error().message());
            ObjectNode event = object("type", "error");
            event.set("error", body);
            return List.of(sse("error", event));
        }

        private SseEvent sse(String type, ObjectNode payload) {
            return SseEvent.event(type, JsonSupport.write(payload));
        }

        private ObjectNode object(String key, String value) {
            return JsonSupport.objectNode().put(key, value);
        }

        private ObjectNode object(String key, int value) {
            return JsonSupport.objectNode().put(key, value);
        }
    }
}
