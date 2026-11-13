package app.maltese.hyperllm.protocol.adapter.openai;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapter;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamReader;
import app.maltese.hyperllm.protocol.adapter.ProtocolStreamWriter;
import app.maltese.hyperllm.protocol.adapter.StreamWriteContext;
import app.maltese.hyperllm.protocol.capability.Capability;
import app.maltese.hyperllm.protocol.capability.CapabilityRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.error.ProtocolException;
import app.maltese.hyperllm.protocol.ir.IrContentBlock;
import app.maltese.hyperllm.protocol.ir.IrThinkingReplay;
import app.maltese.hyperllm.protocol.ir.IrContentType;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import app.maltese.hyperllm.protocol.ir.IrFinishReason;
import app.maltese.hyperllm.protocol.ir.IrMediaSource;
import app.maltese.hyperllm.protocol.ir.IrMessage;
import app.maltese.hyperllm.protocol.ir.IrRequest;
import app.maltese.hyperllm.protocol.ir.IrResponse;
import app.maltese.hyperllm.protocol.ir.IrRole;
import app.maltese.hyperllm.protocol.ir.IrState;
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
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Consumer;

import static app.maltese.hyperllm.protocol.ir.IrContentType.REFUSAL;
import static app.maltese.hyperllm.protocol.ir.IrContentType.TEXT;
import static app.maltese.hyperllm.protocol.ir.IrContentType.THINKING;
import static app.maltese.hyperllm.protocol.ir.IrContentType.TOOL_CALL;

/**
 * OpenAI Responses reader/writer.
 */
public final class OpenAiResponsesAdapter implements ProtocolAdapter {

    private static final Set<String> REQUEST_FIELDS = Set.of(
            "model", "input", "instructions", "tools", "tool_choice",
            "max_output_tokens", "temperature", "top_p", "stream", "store",
            "previous_response_id", "background", "parallel_tool_calls");
    private static final Set<String> MESSAGE_ITEM_FIELDS = Set.of("type", "role", "content");
    private static final Set<String> FUNCTION_CALL_ITEM_FIELDS =
            Set.of("type", "id", "call_id", "name", "arguments", "status");
    private static final Set<String> FUNCTION_CALL_OUTPUT_FIELDS =
            Set.of("type", "id", "call_id", "output", "status");
    private static final Set<String> REASONING_ITEM_FIELDS =
            Set.of("type", "id", "summary", "content", "encrypted_content", "status");
    private static final Set<String> SUMMARY_TEXT_FIELDS = Set.of("type", "text");
    private static final Set<String> REASONING_TEXT_FIELDS = Set.of("type", "text");
    private static final Set<String> INPUT_TEXT_FIELDS = Set.of("type", "text");
    private static final Set<String> OUTPUT_TEXT_FIELDS = Set.of("type", "text", "annotations");
    private static final Set<String> INPUT_IMAGE_FIELDS =
            Set.of("type", "image_url", "file_id", "detail");
    private static final Set<String> INPUT_FILE_FIELDS =
            Set.of("type", "file_id", "filename");
    private static final Set<String> REFUSAL_FIELDS = Set.of("type", "refusal");
    private static final Set<String> TOOL_FIELDS =
            Set.of("type", "name", "description", "parameters", "strict");
    private static final Set<String> TOOL_CHOICE_FIELDS = Set.of("type", "name");
    private static final Set<String> USAGE_FIELDS = Set.of(
            "input_tokens", "output_tokens", "total_tokens",
            "input_tokens_details", "output_tokens_details");
    private static final Set<String> INPUT_DETAILS_FIELDS = Set.of("cached_tokens");
    private static final Set<String> OUTPUT_DETAILS_FIELDS = Set.of("reasoning_tokens");
    private static final Set<String> RESPONSE_FIELDS = Set.of(
            "id", "object", "created_at", "model", "status", "output", "usage",
            "incomplete_details", "error", "previous_response_id", "store",
            "background", "parallel_tool_calls", "tool_choice", "tools",
            "temperature", "top_p", "max_output_tokens", "truncation", "text",
            "reasoning", "metadata", "instructions");
    private static final Set<String> OUTPUT_MESSAGE_FIELDS =
            Set.of("type", "id", "status", "role", "content");
    private static final Set<String> OUTPUT_FUNCTION_CALL_FIELDS =
            Set.of("type", "id", "call_id", "name", "arguments", "status");
    private static final Set<String> OUTPUT_REASONING_FIELDS =
            Set.of("type", "id", "summary", "content", "encrypted_content", "status");
    private static final Set<String> INCOMPLETE_DETAILS_FIELDS = Set.of("reason");
    private static final Set<String> RESPONSE_ERROR_FIELDS =
            Set.of("message", "code", "param", "type");
    private static final Set<String> ERROR_ENVELOPE_FIELDS = Set.of("error");
    private static final Set<String> ERROR_OBJECT_FIELDS =
            Set.of("message", "type", "param", "code");

    private static final Set<String> CREATED_FIELDS = Set.of("type", "response");
    private static final Set<String> IN_PROGRESS_FIELDS = Set.of("type", "response");
    private static final Set<String> OUTPUT_ITEM_ADDED_FIELDS =
            Set.of("type", "output_index", "item");
    private static final Set<String> CONTENT_PART_ADDED_FIELDS =
            Set.of("type", "item_id", "output_index", "content_index", "part");
    private static final Set<String> OUTPUT_TEXT_DELTA_FIELDS =
            Set.of("type", "item_id", "output_index", "content_index", "delta");
    private static final Set<String> REFUSAL_DELTA_FIELDS =
            Set.of("type", "item_id", "output_index", "content_index", "delta");
    private static final Set<String> REASONING_DELTA_FIELDS =
            Set.of("type", "item_id", "output_index", "summary_index", "delta");
    private static final Set<String> FUNCTION_ARGS_DELTA_FIELDS =
            Set.of("type", "item_id", "output_index", "delta");
    private static final Set<String> CONTENT_PART_DONE_FIELDS =
            Set.of("type", "item_id", "output_index", "content_index", "part");
    private static final Set<String> OUTPUT_ITEM_DONE_FIELDS =
            Set.of("type", "output_index", "item");
    private static final Set<String> COMPLETED_FIELDS = Set.of("type", "response");
    private static final Set<String> INCOMPLETE_FIELDS = Set.of("type", "response");
    private static final Set<String> FAILED_FIELDS = Set.of("type", "response");
    private static final Set<String> ERROR_EVENT_FIELDS =
            Set.of("type", "code", "message", "param");

    private final CapabilityRegistry capabilities;

    public OpenAiResponsesAdapter() {
        this(CapabilityRegistry.defaults());
    }

    public OpenAiResponsesAdapter(CapabilityRegistry capabilities) {
        if (capabilities == null) {
            throw new IllegalArgumentException("capabilities must not be null");
        }
        this.capabilities = capabilities;
    }

    @Override
    public Protocol protocol() {
        return Protocol.OPENAI_RESPONSES;
    }

    private static final int ITEM_BIT_TYPE = 1 << 0;
    private static final int ITEM_BIT_ROLE = 1 << 1;
    private static final int ITEM_BIT_CONTENT = 1 << 2;
    private static final int ITEM_BIT_ID = 1 << 3;
    private static final int ITEM_BIT_CALL_ID = 1 << 4;
    private static final int ITEM_BIT_NAME = 1 << 5;
    private static final int ITEM_BIT_ARGUMENTS = 1 << 6;
    private static final int ITEM_BIT_OUTPUT = 1 << 7;
    private static final int ITEM_BIT_STATUS = 1 << 8;
    private static final int ITEM_BIT_SUMMARY = 1 << 9;
    private static final int ITEM_BIT_ENCRYPTED_CONTENT = 1 << 10;

    private static final int ITEM_MASK_MESSAGE = ITEM_BIT_TYPE | ITEM_BIT_ROLE | ITEM_BIT_CONTENT;
    private static final int ITEM_MASK_FUNCTION_CALL =
            ITEM_BIT_TYPE | ITEM_BIT_ID | ITEM_BIT_CALL_ID | ITEM_BIT_NAME
                    | ITEM_BIT_ARGUMENTS | ITEM_BIT_STATUS;
    private static final int ITEM_MASK_FUNCTION_CALL_OUTPUT =
            ITEM_BIT_TYPE | ITEM_BIT_ID | ITEM_BIT_CALL_ID | ITEM_BIT_OUTPUT | ITEM_BIT_STATUS;
    private static final int ITEM_MASK_REASONING =
            ITEM_BIT_TYPE | ITEM_BIT_ID | ITEM_BIT_SUMMARY | ITEM_BIT_CONTENT
                    | ITEM_BIT_ENCRYPTED_CONTENT | ITEM_BIT_STATUS;

    private static final int RPART_BIT_TYPE = 1 << 0;
    private static final int RPART_BIT_TEXT = 1 << 1;
    private static final int RPART_BIT_ANNOTATIONS = 1 << 2;
    private static final int RPART_BIT_IMAGE_URL = 1 << 3;
    private static final int RPART_BIT_FILE_ID = 1 << 4;
    private static final int RPART_BIT_DETAIL = 1 << 5;
    private static final int RPART_BIT_FILENAME = 1 << 6;
    private static final int RPART_BIT_REFUSAL = 1 << 7;

    private static final int RPART_MASK_INPUT_TEXT = RPART_BIT_TYPE | RPART_BIT_TEXT;
    private static final int RPART_MASK_OUTPUT_TEXT =
            RPART_BIT_TYPE | RPART_BIT_TEXT | RPART_BIT_ANNOTATIONS;
    private static final int RPART_MASK_IMAGE =
            RPART_BIT_TYPE | RPART_BIT_IMAGE_URL | RPART_BIT_FILE_ID | RPART_BIT_DETAIL;
    private static final int RPART_MASK_FILE =
            RPART_BIT_TYPE | RPART_BIT_FILE_ID | RPART_BIT_FILENAME;
    private static final int RPART_MASK_REFUSAL = RPART_BIT_TYPE | RPART_BIT_REFUSAL;

    @Override
    public IrRequest readRequest(byte[] utf8Body) {
        try (Utf8JsonCursor cursor = new Utf8JsonCursor(utf8Body)) {
            if (cursor.nextToken() == null) {
                throw ProtocolException.invalidRequest("JSON body must not be empty");
            }
            cursor.requireObject("responses request");

            String model = null;
            String instructions = null;
            List<IrMessage> messages = null;
            JsonNode toolsNode = null;
            JsonNode toolChoiceNode = null;
            Integer maxOutputTokens = null;
            Double temperature = null;
            Double topP = null;
            boolean stream = false;
            Boolean store = null;
            String previousResponseId = null;
            Boolean background = null;
            Boolean parallelToolCalls = null;

            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String field = cursor.currentName();
                cursor.nextToken();
                switch (field) {
                    case "model" -> model = cursor.readRequiredString("responses request", "model");
                    case "instructions" -> instructions = cursor.readNullableString(
                            "responses request", "instructions");
                    case "input" -> {
                        if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                            throw ProtocolException.invalidRequest(
                                    "responses request requires field 'input'");
                        }
                        messages = readInput(cursor);
                    }
                    case "tools" -> toolsNode = cursor.readTree();
                    case "tool_choice" -> toolChoiceNode = cursor.readTree();
                    case "max_output_tokens" -> maxOutputTokens = cursor.readInt(
                            "responses request", "max_output_tokens");
                    case "temperature" -> temperature = cursor.readDouble(
                            "responses request", "temperature");
                    case "top_p" -> topP = cursor.readDouble("responses request", "top_p");
                    case "stream" -> stream = cursor.readBoolean("responses request", "stream");
                    case "store" -> store = cursor.readNullableBoolean(
                            "responses request", "store");
                    case "previous_response_id" -> previousResponseId = cursor.readNullableString(
                            "responses request", "previous_response_id");
                    case "background" -> background = cursor.readNullableBoolean(
                            "responses request", "background");
                    case "parallel_tool_calls" -> parallelToolCalls = cursor.readNullableBoolean(
                            "responses request", "parallel_tool_calls");
                    default -> throw ProtocolException.invalidRequest(
                            "responses request contains unknown field '" + field + "'");
                }
            }

            if (model == null) {
                throw ProtocolException.invalidRequest("responses request requires field 'model'");
            }
            if (messages == null) {
                throw ProtocolException.invalidRequest("responses request requires field 'input'");
            }

            List<IrTool> tools = readTools(toolsNode);
            IrToolChoice toolChoice = readToolChoice(toolChoiceNode, tools);
            IrState state = new IrState(previousResponseId, store, background);
            requireStateCapabilities(state);

            return new IrRequest(
                    model,
                    messages,
                    stream,
                    true,
                    maxOutputTokens,
                    temperature,
                    topP,
                    List.of(),
                    tools,
                    toolChoice,
                    parallelToolCalls,
                    state,
                    instructions);
        }
    }

    @Override
    public IrRequest readRequest(JsonNode wire) {
        JsonFields.requireOnly(wire, "responses request", REQUEST_FIELDS);
        String model = JsonFields.requireString(wire, "model", "responses request");
        String instructions = optionalNullableString(wire, "instructions", "responses request");
        JsonNode input = JsonFields.requireField(wire, "input", "responses request");
        List<IrMessage> messages = readInput(input);

        List<IrTool> tools = readTools(wire.get("tools"));
        IrToolChoice toolChoice = readToolChoice(wire.get("tool_choice"), tools);
        IrState state = new IrState(
                optionalNullableString(wire, "previous_response_id", "responses request"),
                optionalNullableBoolean(wire, "store", "responses request"),
                optionalNullableBoolean(wire, "background", "responses request"));
        requireStateCapabilities(state);

        return new IrRequest(
                model,
                messages,
                Boolean.TRUE.equals(JsonFields.optionalBoolean(
                        wire, "stream", "responses request")),
                true,
                JsonFields.optionalInt(wire, "max_output_tokens", "responses request"),
                JsonFields.optionalDouble(wire, "temperature", "responses request"),
                JsonFields.optionalDouble(wire, "top_p", "responses request"),
                List.of(),
                tools,
                toolChoice,
                optionalNullableBoolean(wire, "parallel_tool_calls", "responses request"),
                state,
                instructions);
    }

    @Override
    public void writeRequest(IrRequest request, JsonGenerator out) {
        if (request.temperature() != null && request.temperature() > 2) {
            throw ProtocolException.invalidRequest(
                    "responses temperature must be between 0 and 2");
        }
        if (!request.stop().isEmpty()) {
            throw ProtocolException.invalidRequest(
                    "responses does not support stop sequences");
        }
        IrState state = request.state();
        if (state != null && !state.isEmpty()) {
            requireStateCapabilities(state);
        }

        out.writeStartObject();
        out.writeStringProperty("model", request.model());
        writeState(out, state);

        if (request.instructions() != null) {
            out.writeStringProperty("instructions", request.instructions());
        }

        out.writeArrayPropertyStart("input");
        for (IrMessage message : request.messages()) {
            for (IrMessage part : message.splitToolResults()) {
                writeMessage(out, part);
            }
        }
        out.writeEndArray();

        if (request.maxTokens() != null) {
            out.writeNumberProperty("max_output_tokens", request.maxTokens());
        }
        if (request.temperature() != null) {
            out.writeNumberProperty("temperature", request.temperature());
        }
        if (request.topP() != null) {
            out.writeNumberProperty("top_p", request.topP());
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
        }
        out.writeEndObject();
    }

    @Override
    public IrResponse readResponse(JsonNode wire) {
        JsonFields.requireOnly(wire, "responses response", RESPONSE_FIELDS);
        String object = JsonFields.requireString(wire, "object", "responses response");
        if (!"response".equals(object)) {
            throw ProtocolException.invalidRequest(
                    "responses response object must be 'response'");
        }
        String id = JsonFields.requireString(wire, "id", "responses response");
        String model = JsonFields.requireString(wire, "model", "responses response");
        long createdAt = JsonFields.requireInt(wire, "created_at", "responses response");
        String status = JsonFields.requireString(wire, "status", "responses response");
        if (wire.has("error") && !wire.get("error").isNull()) {
            throw new ProtocolException(readResponseError(wire.get("error")));
        }
        List<IrContentBlock> content = new ArrayList<>();
        JsonNode output = JsonFields.requireArray(wire, "output", "responses response");
        for (int i = 0; i < output.size(); i++) {
            content.addAll(readOutputItem(output.get(i), "responses output[" + i + "]"));
        }
        IrUsage usage = wire.has("usage") && !wire.get("usage").isNull()
                ? readUsage(wire.get("usage"))
                : IrUsage.empty(UsageSource.ESTIMATED);
        IrFinishReason finishReason = responseFinishReason(wire, status, content);
        return new IrResponse(id, model, createdAt, content, usage, finishReason);
    }

    @Override
    public JsonNode writeResponse(IrResponse response) {
        ObjectNode out = JsonSupport.objectNode();
        out.put("id", response.id());
        out.put("object", "response");
        out.put("created_at", response.createdAt());
        out.put("model", response.model());
        out.put("status", responseStatus(response.finishReason()));

        ArrayNode output = out.putArray("output");
        writeResponseOutput(output, response);

        if (response.finishReason() == IrFinishReason.LENGTH
                || response.finishReason() == IrFinishReason.CONTENT_FILTER) {
            ObjectNode incomplete = out.putObject("incomplete_details");
            incomplete.put("reason", response.finishReason() == IrFinishReason.LENGTH
                    ? "max_output_tokens" : "content_filter");
        }
        if (response.usage() != null) {
            out.set("usage", writeUsage(response.usage()));
        }
        return out;
    }

    @Override
    public IrError readError(JsonNode wire) {
        JsonFields.requireObject(wire, "responses error");
        if (wire.has("error")) {
            JsonFields.requireOnly(wire, "responses error", ERROR_ENVELOPE_FIELDS);
            return readResponseError(wire.get("error"));
        }
        JsonFields.requireOnly(wire, "responses error", ERROR_EVENT_FIELDS);
        String message = JsonFields.requireString(wire, "message", "responses error");
        String code = optionalNullableString(wire, "code", "responses error");
        return mapError(code, message);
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

    @Override
    public ProtocolStreamReader streamReader() {
        return new ResponsesStreamReader();
    }

    @Override
    public ProtocolStreamWriter streamWriter(StreamWriteContext context) {
        if (context == null) {
            throw new IllegalArgumentException("context must not be null");
        }
        return new ResponsesStreamWriter(context);
    }

    private static List<IrMessage> readInput(Utf8JsonCursor cursor) {
        if (cursor.currentToken() == JsonToken.VALUE_STRING) {
            return List.of(new IrMessage(
                    IrRole.USER,
                    List.of(new IrContentBlock.TextBlock(cursor.readRawText()))));
        }
        if (cursor.currentToken() != JsonToken.START_ARRAY) {
            throw ProtocolException.invalidRequest(
                    "responses input must be a string or an array of items");
        }
        List<IrMessage> messages = new ArrayList<>();
        int index = 0;
        while (cursor.nextToken() != JsonToken.END_ARRAY) {
            IrMessage msg = readInputItem(cursor, "responses input[" + index + "]");
            if (msg != null) {
                messages.add(msg);
            }
            index++;
        }
        return List.copyOf(messages);
    }

    private static IrMessage readInputItem(Utf8JsonCursor cursor, String context) {
        cursor.requireObject(context);
        int seenMask = 0;
        String type = null;
        String role = null;
        boolean contentNull = false;
        JsonText contentString = null;
        List<ParsedResponsesPart> contentParts = null;
        String id = null;
        String callId = null;
        String name = null;
        String arguments = null;
        JsonText output = null;
        String status = null;
        JsonNode summary = null;
        String encryptedContent = null;

        while (cursor.nextToken() != JsonToken.END_OBJECT) {
            String field = cursor.currentName();
            cursor.nextToken();
            switch (field) {
                case "type" -> {
                    seenMask |= ITEM_BIT_TYPE;
                    type = cursor.readNullableString(context, "type");
                }
                case "role" -> {
                    seenMask |= ITEM_BIT_ROLE;
                    role = cursor.readRequiredString(context, "role");
                }
                case "content" -> {
                    seenMask |= ITEM_BIT_CONTENT;
                    if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                        contentNull = true;
                        contentString = null;
                        contentParts = null;
                    } else if (cursor.currentToken() == JsonToken.VALUE_STRING) {
                        contentNull = false;
                        contentString = cursor.readRawText();
                        contentParts = null;
                    } else if (cursor.currentToken() == JsonToken.START_ARRAY) {
                        contentNull = false;
                        contentString = null;
                        contentParts = readParsedContentParts(cursor, context + " content");
                    } else {
                        throw ProtocolException.invalidRequest(
                                context + " content must be a string or an array");
                    }
                }
                case "id" -> {
                    seenMask |= ITEM_BIT_ID;
                    id = cursor.readNullableString(context, "id");
                }
                case "call_id" -> {
                    seenMask |= ITEM_BIT_CALL_ID;
                    callId = cursor.readRequiredString(context, "call_id");
                }
                case "name" -> {
                    seenMask |= ITEM_BIT_NAME;
                    name = cursor.readRequiredString(context, "name");
                }
                case "arguments" -> {
                    seenMask |= ITEM_BIT_ARGUMENTS;
                    arguments = cursor.readRequiredString(context, "arguments");
                }
                case "output" -> {
                    seenMask |= ITEM_BIT_OUTPUT;
                    output = cursor.readRequiredRawText(context, "output");
                }
                case "status" -> {
                    seenMask |= ITEM_BIT_STATUS;
                    status = cursor.readNullableString(context, "status");
                }
                case "summary" -> {
                    seenMask |= ITEM_BIT_SUMMARY;
                    summary = cursor.readTree();
                }
                case "encrypted_content" -> {
                    seenMask |= ITEM_BIT_ENCRYPTED_CONTENT;
                    encryptedContent = cursor.readNullableString(context, "encrypted_content");
                }
                default -> throw ProtocolException.invalidRequest(
                        context + " contains unknown field '" + field + "'");
            }
        }

        if (type == null || "message".equals(type)) {
            requireItemMask(seenMask, ITEM_MASK_MESSAGE, context);
            if (role == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'role'");
            }
            IrRole irRole = switch (role) {
                case "system" -> IrRole.SYSTEM;
                case "developer" -> IrRole.DEVELOPER;
                case "user" -> IrRole.USER;
                case "assistant" -> IrRole.ASSISTANT;
                default -> throw ProtocolException.invalidRequest(
                        context + " has unsupported role '" + role + "'");
            };
            if ((seenMask & ITEM_BIT_CONTENT) == 0 || contentNull) {
                throw ProtocolException.invalidRequest(context + " requires field 'content'");
            }
            List<IrContentBlock> blocks;
            if (contentString != null) {
                blocks = List.of(new IrContentBlock.TextBlock(contentString));
            } else {
                blocks = toMessageContentBlocks(contentParts);
            }
            return new IrMessage(irRole, blocks);
        }
        if ("function_call".equals(type)) {
            requireItemMask(seenMask, ITEM_MASK_FUNCTION_CALL, context);
            if (callId == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'call_id'");
            }
            if (name == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'name'");
            }
            if (arguments == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'arguments'");
            }
            JsonNode parsed = arguments.isBlank() ? JsonSupport.objectNode()
                    : JsonSupport.parse(arguments);
            if (!parsed.isObject()) {
                throw ProtocolException.invalidRequest(
                        context + " arguments must be a JSON object");
            }
            return new IrMessage(IrRole.ASSISTANT, List.of(
                    new IrContentBlock.ToolCallBlock(callId, name, parsed)));
        }
        if ("function_call_output".equals(type)) {
            requireItemMask(seenMask, ITEM_MASK_FUNCTION_CALL_OUTPUT, context);
            if (callId == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'call_id'");
            }
            if (output == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'output'");
            }
            return new IrMessage(IrRole.TOOL, List.of(
                    new IrContentBlock.ToolResultBlock(
                            callId,
                            List.of(new IrContentBlock.TextBlock(output)),
                            false)));
        }
        if ("reasoning".equals(type)) {
            requireItemMask(seenMask, ITEM_MASK_REASONING, context);
            if (id == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'id'");
            }
            if (summary == null || summary.isNull()) {
                throw ProtocolException.invalidRequest(context + " requires field 'summary'");
            }
            if (!summary.isArray()) {
                throw ProtocolException.invalidRequest(
                        context + " field 'summary' must be an array");
            }
            List<String> summaryList = readReasoningParts(summary, "summary_text", context);
            List<String> reasoningContent = null;
            if ((seenMask & ITEM_BIT_CONTENT) != 0) {
                if (contentNull) {
                    throw ProtocolException.invalidRequest(context + " requires field 'content'");
                }
                if (contentParts == null) {
                    throw ProtocolException.invalidRequest(
                            context + " field 'content' must be an array");
                }
                reasoningContent = toReasoningContentTexts(contentParts, context);
            }
            try {
                IrThinkingReplay.OpenAiResponses replay = new IrThinkingReplay.OpenAiResponses(
                        id, summaryList, reasoningContent, encryptedContent, status);
                return new IrMessage(IrRole.ASSISTANT,
                        List.of(IrContentBlock.ThinkingBlock.responses(replay)));
            } catch (IllegalArgumentException e) {
                throw ProtocolException.invalidRequest(context + " " + e.getMessage());
            }
        }
        throw unsupportedHostedType(type, context);
    }

    private static List<ParsedResponsesPart> readParsedContentParts(
            Utf8JsonCursor cursor, String context
    ) {
        List<ParsedResponsesPart> parts = new ArrayList<>();
        int index = 0;
        while (cursor.nextToken() != JsonToken.END_ARRAY) {
            String partContext = context + "[" + index + "]";
            cursor.requireObject(partContext);
            int seenMask = 0;
            String type = null;
            JsonText text = null;
            String imageUrl = null;
            String fileId = null;
            String detail = null;
            String filename = null;
            String refusal = null;

            while (cursor.nextToken() != JsonToken.END_OBJECT) {
                String field = cursor.currentName();
                cursor.nextToken();
                switch (field) {
                    case "type" -> {
                        seenMask |= RPART_BIT_TYPE;
                        type = cursor.readRequiredString(partContext, "type");
                    }
                    case "text" -> {
                        seenMask |= RPART_BIT_TEXT;
                        text = cursor.readRequiredRawText(partContext, "text");
                    }
                    case "annotations" -> {
                        seenMask |= RPART_BIT_ANNOTATIONS;
                        cursor.skipValue();
                    }
                    case "image_url" -> {
                        seenMask |= RPART_BIT_IMAGE_URL;
                        imageUrl = cursor.readNullableString(partContext, "image_url");
                    }
                    case "file_id" -> {
                        seenMask |= RPART_BIT_FILE_ID;
                        fileId = cursor.readNullableString(partContext, "file_id");
                    }
                    case "detail" -> {
                        seenMask |= RPART_BIT_DETAIL;
                        detail = cursor.readNullableString(partContext, "detail");
                    }
                    case "filename" -> {
                        seenMask |= RPART_BIT_FILENAME;
                        filename = cursor.readNullableString(partContext, "filename");
                    }
                    case "refusal" -> {
                        seenMask |= RPART_BIT_REFUSAL;
                        refusal = cursor.readRequiredString(partContext, "refusal");
                    }
                    default -> throw ProtocolException.invalidRequest(
                            partContext + " contains unknown field '" + field + "'");
                }
            }
            parts.add(new ParsedResponsesPart(
                    partContext, seenMask, type, text, imageUrl, fileId, detail, filename, refusal));
            index++;
        }
        return parts;
    }

    private static List<IrContentBlock> toMessageContentBlocks(List<ParsedResponsesPart> parts) {
        List<IrContentBlock> blocks = new ArrayList<>(parts.size());
        for (ParsedResponsesPart part : parts) {
            String context = part.context;
            if (part.type == null) {
                throw ProtocolException.invalidRequest(context + " requires field 'type'");
            }
            blocks.add(switch (part.type) {
                case "input_text" -> {
                    requireResponsesPartMask(part.seenMask, RPART_MASK_INPUT_TEXT, context);
                    if (part.text == null) {
                        throw ProtocolException.invalidRequest(context + " requires field 'text'");
                    }
                    yield new IrContentBlock.TextBlock(part.text);
                }
                case "output_text" -> {
                    requireResponsesPartMask(part.seenMask, RPART_MASK_OUTPUT_TEXT, context);
                    if (part.text == null) {
                        throw ProtocolException.invalidRequest(context + " requires field 'text'");
                    }
                    yield new IrContentBlock.TextBlock(part.text);
                }
                case "input_image" -> {
                    requireResponsesPartMask(part.seenMask, RPART_MASK_IMAGE, context);
                    if ((part.imageUrl == null) == (part.fileId == null)) {
                        throw ProtocolException.invalidRequest(
                                context + " requires exactly one of image_url or file_id");
                    }
                    IrMediaSource source = part.imageUrl != null
                            ? parseImageUrl(part.imageUrl)
                            : new IrMediaSource.FileId(part.fileId);
                    yield new IrContentBlock.ImageBlock(source, part.detail);
                }
                case "input_file" -> {
                    requireResponsesPartMask(part.seenMask, RPART_MASK_FILE, context);
                    if (part.fileId == null) {
                        throw ProtocolException.invalidRequest(
                                context + " requires field 'file_id'");
                    }
                    yield new IrContentBlock.FileBlock(
                            new IrMediaSource.FileId(part.fileId), part.filename);
                }
                case "refusal" -> {
                    requireResponsesPartMask(part.seenMask, RPART_MASK_REFUSAL, context);
                    if (part.refusal == null) {
                        throw ProtocolException.invalidRequest(
                                context + " requires field 'refusal'");
                    }
                    yield new IrContentBlock.RefusalBlock(part.refusal);
                }
                default -> throw ProtocolException.invalidRequest(
                        context + " has unsupported content part type '" + part.type + "'");
            });
        }
        return List.copyOf(blocks);
    }

    private static List<String> toReasoningContentTexts(
            List<ParsedResponsesPart> parts, String itemContext
    ) {
        List<String> texts = new ArrayList<>(parts.size());
        for (ParsedResponsesPart part : parts) {
            requireResponsesPartMask(part.seenMask, RPART_MASK_INPUT_TEXT,
                    itemContext + " reasoning_text");
            if (!"reasoning_text".equals(part.type)) {
                throw ProtocolException.invalidRequest(itemContext + " expected reasoning_text");
            }
            if (part.text == null) {
                throw ProtocolException.invalidRequest(itemContext + " requires field 'text'");
            }
            texts.add(part.text.asString());
        }
        return List.copyOf(texts);
    }

    private static void requireItemMask(int seenMask, int allowedMask, String context) {
        int extra = seenMask & ~allowedMask;
        if (extra != 0) {
            throw ProtocolException.invalidRequest(
                    context + " contains unknown field '" + firstItemBitName(extra) + "'");
        }
    }

    private static String firstItemBitName(int mask) {
        if ((mask & ITEM_BIT_ROLE) != 0) return "role";
        if ((mask & ITEM_BIT_CONTENT) != 0) return "content";
        if ((mask & ITEM_BIT_ID) != 0) return "id";
        if ((mask & ITEM_BIT_CALL_ID) != 0) return "call_id";
        if ((mask & ITEM_BIT_NAME) != 0) return "name";
        if ((mask & ITEM_BIT_ARGUMENTS) != 0) return "arguments";
        if ((mask & ITEM_BIT_OUTPUT) != 0) return "output";
        if ((mask & ITEM_BIT_STATUS) != 0) return "status";
        if ((mask & ITEM_BIT_SUMMARY) != 0) return "summary";
        if ((mask & ITEM_BIT_ENCRYPTED_CONTENT) != 0) return "encrypted_content";
        return "type";
    }

    private static void requireResponsesPartMask(int seenMask, int allowedMask, String context) {
        int extra = seenMask & ~allowedMask;
        if (extra != 0) {
            throw ProtocolException.invalidRequest(
                    context + " contains unknown field '" + firstPartBitName(extra) + "'");
        }
    }

    private static String firstPartBitName(int mask) {
        if ((mask & RPART_BIT_TEXT) != 0) return "text";
        if ((mask & RPART_BIT_ANNOTATIONS) != 0) return "annotations";
        if ((mask & RPART_BIT_IMAGE_URL) != 0) return "image_url";
        if ((mask & RPART_BIT_FILE_ID) != 0) return "file_id";
        if ((mask & RPART_BIT_DETAIL) != 0) return "detail";
        if ((mask & RPART_BIT_FILENAME) != 0) return "filename";
        if ((mask & RPART_BIT_REFUSAL) != 0) return "refusal";
        return "type";
    }

    private record ParsedResponsesPart(
            String context,
            int seenMask,
            String type,
            JsonText text,
            String imageUrl,
            String fileId,
            String detail,
            String filename,
            String refusal
    ) {
    }

    private static List<IrMessage> readInput(JsonNode input) {
        if (input.isString()) {
            return List.of(IrMessage.text(IrRole.USER, input.asString()));
        }
        if (!input.isArray()) {
            throw ProtocolException.invalidRequest(
                    "responses input must be a string or an array of items");
        }
        List<IrMessage> messages = new ArrayList<>();
        for (int i = 0; i < input.size(); i++) {
            JsonNode item = input.get(i);
            String context = "responses input[" + i + "]";
            JsonFields.requireObject(item, context);
            String type = optionalNullableString(item, "type", context);
            if (type == null || "message".equals(type)) {
                messages.add(readMessageItem(item, context));
            } else if ("function_call".equals(type)) {
                messages.add(readFunctionCallItem(item, context));
            } else if ("function_call_output".equals(type)) {
                messages.add(readFunctionCallOutput(item, context));
            } else if ("reasoning".equals(type)) {
                IrMessage reasoning = readReasoningItem(item, context);
                if (reasoning != null) {
                    messages.add(reasoning);
                }
            } else {
                throw unsupportedHostedType(type, context);
            }
        }
        return List.copyOf(messages);
    }

    private static IrMessage readMessageItem(JsonNode item, String context) {
        JsonFields.requireOnly(item, context, MESSAGE_ITEM_FIELDS);
        String role = JsonFields.requireString(item, "role", context);
        IrRole irRole = switch (role) {
            case "system" -> IrRole.SYSTEM;
            case "developer" -> IrRole.DEVELOPER;
            case "user" -> IrRole.USER;
            case "assistant" -> IrRole.ASSISTANT;
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported role '" + role + "'");
        };
        JsonNode content = JsonFields.requireField(item, "content", context);
        return new IrMessage(irRole, readContent(content, context + " content"));
    }

    private static IrMessage readFunctionCallItem(JsonNode item, String context) {
        JsonFields.requireOnly(item, context, FUNCTION_CALL_ITEM_FIELDS);
        String callId = JsonFields.requireString(item, "call_id", context);
        String name = JsonFields.requireString(item, "name", context);
        String arguments = JsonFields.requireString(item, "arguments", context);
        JsonNode parsed = arguments.isBlank() ? JsonSupport.objectNode()
                : JsonSupport.parse(arguments);
        if (!parsed.isObject()) {
            throw ProtocolException.invalidRequest(
                    context + " arguments must be a JSON object");
        }
        return new IrMessage(IrRole.ASSISTANT, List.of(
                new IrContentBlock.ToolCallBlock(callId, name, parsed)));
    }

    private static IrMessage readFunctionCallOutput(JsonNode item, String context) {
        JsonFields.requireOnly(item, context, FUNCTION_CALL_OUTPUT_FIELDS);
        String callId = JsonFields.requireString(item, "call_id", context);
        String output = JsonFields.requireString(item, "output", context);
        return new IrMessage(IrRole.TOOL, List.of(
                new IrContentBlock.ToolResultBlock(
                        callId,
                        List.of(new IrContentBlock.TextBlock(output)),
                        false)));
    }

    private static IrMessage readReasoningItem(JsonNode item, String context) {
        JsonFields.requireOnly(item, context, REASONING_ITEM_FIELDS);
        String id = JsonFields.requireString(item, "id", context);
        List<String> summary = readReasoningParts(
                JsonFields.requireArray(item, "summary", context), "summary_text", context);
        List<String> content = item.has("content")
                ? readReasoningParts(JsonFields.requireArray(item, "content", context),
                        "reasoning_text", context) : null;
        try {
            IrThinkingReplay.OpenAiResponses replay = new IrThinkingReplay.OpenAiResponses(
                    id, summary, content,
                    optionalNullableString(item, "encrypted_content", context),
                    optionalNullableString(item, "status", context));
            return new IrMessage(IrRole.ASSISTANT,
                    List.of(IrContentBlock.ThinkingBlock.responses(replay)));
        } catch (IllegalArgumentException e) {
            throw ProtocolException.invalidRequest(context + " " + e.getMessage());
        }
    }

    private static List<String> readReasoningParts(JsonNode parts, String type, String context) {
        List<String> text = new ArrayList<>();
        for (JsonNode part : parts) {
            JsonFields.requireOnly(part, context + " " + type, SUMMARY_TEXT_FIELDS);
            if (!type.equals(JsonFields.requireString(part, "type", context))) {
                throw ProtocolException.invalidRequest(context + " expected " + type);
            }
            text.add(JsonFields.requireString(part, "text", context));
        }
        return List.copyOf(text);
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

    private static IrContentBlock readContentPart(JsonNode node, String context) {
        JsonFields.requireObject(node, context);
        String type = JsonFields.requireString(node, "type", context);
        return switch (type) {
            case "input_text", "output_text" -> {
                JsonFields.requireOnly(node, context, type.equals("input_text")
                        ? INPUT_TEXT_FIELDS : OUTPUT_TEXT_FIELDS);
                yield new IrContentBlock.TextBlock(
                        JsonFields.requireString(node, "text", context));
            }
            case "input_image" -> {
                JsonFields.requireOnly(node, context, INPUT_IMAGE_FIELDS);
                String imageUrl = optionalNullableString(node, "image_url", context);
                String fileId = optionalNullableString(node, "file_id", context);
                if ((imageUrl == null) == (fileId == null)) {
                    throw ProtocolException.invalidRequest(
                            context + " requires exactly one of image_url or file_id");
                }
                IrMediaSource source = imageUrl != null
                        ? parseImageUrl(imageUrl)
                        : new IrMediaSource.FileId(fileId);
                yield new IrContentBlock.ImageBlock(
                        source,
                        optionalNullableString(node, "detail", context));
            }
            case "input_file" -> {
                JsonFields.requireOnly(node, context, INPUT_FILE_FIELDS);
                yield new IrContentBlock.FileBlock(
                        new IrMediaSource.FileId(
                                JsonFields.requireString(node, "file_id", context)),
                        optionalNullableString(node, "filename", context));
            }
            case "refusal" -> {
                JsonFields.requireOnly(node, context, REFUSAL_FIELDS);
                yield new IrContentBlock.RefusalBlock(
                        JsonFields.requireString(node, "refusal", context));
            }
            default -> throw ProtocolException.invalidRequest(
                    context + " has unsupported content part type '" + type + "'");
        };
    }

    private static IrMediaSource parseImageUrl(String url) {
        if (url.startsWith("data:")) {
            int comma = url.indexOf(',');
            if (comma < 0) {
                throw ProtocolException.invalidRequest("responses image data URL is malformed");
            }
            String metadata = url.substring(5, comma);
            String data = url.substring(comma + 1);
            if (!metadata.endsWith(";base64")) {
                throw ProtocolException.invalidRequest(
                        "responses image data URL must be base64 encoded");
            }
            String mediaType = metadata.substring(0, metadata.length() - 7);
            if (mediaType.isBlank()) {
                throw ProtocolException.invalidRequest(
                        "responses image data URL requires a media type");
            }
            return new IrMediaSource.Base64(mediaType, data);
        }
        return new IrMediaSource.Url(null, url);
    }

    private static List<IrTool> readTools(JsonNode toolsNode) {
        if (toolsNode == null) {
            return List.of();
        }
        if (!toolsNode.isArray()) {
            throw ProtocolException.invalidRequest("responses tools must be an array");
        }
        List<IrTool> tools = new ArrayList<>();
        for (int i = 0; i < toolsNode.size(); i++) {
            JsonNode tool = toolsNode.get(i);
            String context = "responses tool[" + i + "]";
            JsonFields.requireObject(tool, context);
            String type = JsonFields.requireString(tool, "type", context);
            if (!"function".equals(type)) {
                throw unsupportedHostedType(type, context);
            }
            JsonFields.requireOnly(tool, context, TOOL_FIELDS);
            JsonNode parameters = JsonFields.requireField(tool, "parameters", context);
            if (!parameters.isObject()) {
                throw ProtocolException.invalidRequest(
                        context + " parameters must be an object");
            }
            tools.add(new IrTool(
                    JsonFields.requireString(tool, "name", context),
                    optionalNullableString(tool, "description", context),
                    parameters,
                    optionalNullableBoolean(tool, "strict", context)));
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
                        "responses tool_choice has unsupported value '" + node.asString() + "'");
            };
        }
        JsonFields.requireOnly(node, "responses tool_choice", TOOL_CHOICE_FIELDS);
        String type = JsonFields.requireString(node, "type", "responses tool_choice");
        if (!"function".equals(type)) {
            throw unsupportedHostedType(type, "responses tool_choice");
        }
        if (tools.isEmpty()) {
            throw ProtocolException.invalidRequest(
                    "responses tool_choice requires at least one tool");
        }
        return IrToolChoice.named(
                JsonFields.requireString(node, "name", "responses tool_choice"));
    }

    private static IrUsage readUsage(JsonNode node) {
        JsonFields.requireOnly(node, "responses usage", USAGE_FIELDS);
        int input = JsonFields.requireInt(node, "input_tokens", "responses usage");
        int output = JsonFields.requireInt(node, "output_tokens", "responses usage");
        int cached = 0;
        if (node.has("input_tokens_details") && !node.get("input_tokens_details").isNull()) {
            JsonNode details = node.get("input_tokens_details");
            JsonFields.requireOnly(details, "responses input_tokens_details",
                    INPUT_DETAILS_FIELDS);
            cached = JsonFields.optionalInt(
                    details, "cached_tokens", "responses input_tokens_details") == null
                    ? 0
                    : JsonFields.optionalInt(
                    details, "cached_tokens", "responses input_tokens_details");
        }
        int reasoning = 0;
        if (node.has("output_tokens_details") && !node.get("output_tokens_details").isNull()) {
            JsonNode details = node.get("output_tokens_details");
            JsonFields.requireOnly(details, "responses output_tokens_details",
                    OUTPUT_DETAILS_FIELDS);
            reasoning = JsonFields.optionalInt(
                    details, "reasoning_tokens", "responses output_tokens_details") == null
                    ? 0
                    : JsonFields.optionalInt(
                    details, "reasoning_tokens", "responses output_tokens_details");
        }
        return new IrUsage(input, output, cached, 0, reasoning, UsageSource.UPSTREAM);
    }

    private static List<IrContentBlock> readOutputItem(JsonNode item, String context) {
        JsonFields.requireObject(item, context);
        String type = JsonFields.requireString(item, "type", context);
        return switch (type) {
            case "message" -> {
                JsonFields.requireOnly(item, context, OUTPUT_MESSAGE_FIELDS);
                if (!"assistant".equals(JsonFields.requireString(item, "role", context))) {
                    throw ProtocolException.invalidRequest(
                            context + " message role must be 'assistant'");
                }
                yield readContent(JsonFields.requireArray(item, "content", context),
                        context + " content");
            }
            case "function_call" -> {
                JsonFields.requireOnly(item, context, OUTPUT_FUNCTION_CALL_FIELDS);
                String arguments = JsonFields.requireString(item, "arguments", context);
                JsonNode parsed = arguments.isBlank() ? JsonSupport.objectNode()
                        : JsonSupport.parse(arguments);
                if (!parsed.isObject()) {
                    throw ProtocolException.invalidRequest(
                            context + " arguments must be a JSON object");
                }
                yield List.of(new IrContentBlock.ToolCallBlock(
                        JsonFields.requireString(item, "call_id", context),
                        JsonFields.requireString(item, "name", context),
                        parsed));
            }
            case "reasoning" -> {
                IrMessage reasoning = readReasoningItem(item, context);
                yield reasoning == null ? List.of() : reasoning.content();
            }
            default -> throw unsupportedHostedType(type, context);
        };
    }

    private static IrFinishReason responseFinishReason(
            JsonNode wire,
            String status,
            List<IrContentBlock> content
    ) {
        if ("failed".equals(status) || "cancelled".equals(status)) {
            return IrFinishReason.ERROR;
        }
        if ("incomplete".equals(status)) {
            if (!wire.has("incomplete_details") || wire.get("incomplete_details").isNull()) {
                return IrFinishReason.UNKNOWN;
            }
            JsonNode details = wire.get("incomplete_details");
            JsonFields.requireOnly(details, "responses incomplete_details",
                    INCOMPLETE_DETAILS_FIELDS);
            String reason = optionalNullableString(
                    details, "reason", "responses incomplete_details");
            if (reason == null) {
                return IrFinishReason.UNKNOWN;
            }
            return switch (reason) {
                case "max_output_tokens" -> IrFinishReason.LENGTH;
                case "content_filter" -> IrFinishReason.CONTENT_FILTER;
                default -> IrFinishReason.UNKNOWN;
            };
        }
        return content.stream().anyMatch(block -> block.type() == IrContentType.TOOL_CALL)
                ? IrFinishReason.TOOL_CALLS
                : IrFinishReason.STOP;
    }

    private static IrError readResponseError(JsonNode error) {
        JsonFields.requireOnly(error, "responses error body", RESPONSE_ERROR_FIELDS);
        String message = JsonFields.requireString(error, "message", "responses error body");
        String code = optionalNullableString(error, "code", "responses error body");
        String type = optionalNullableString(error, "type", "responses error body");
        return mapError(code != null ? code : type, message);
    }

    private static IrError mapError(String code, String message) {
        IrErrorType type = switch (code == null ? "" : code) {
            case "invalid_request_error", "invalid_request" -> IrErrorType.INVALID_REQUEST;
            case "authentication_error" -> IrErrorType.AUTHENTICATION;
            case "permission_error" -> IrErrorType.PERMISSION;
            case "not_found_error" -> IrErrorType.NOT_FOUND;
            case "rate_limit_error", "rate_limit_exceeded" -> IrErrorType.RATE_LIMIT;
            case "timeout_error" -> IrErrorType.TIMEOUT;
            case "overloaded_error" -> IrErrorType.OVERLOADED;
            default -> IrErrorType.UPSTREAM_ERROR;
        };
        boolean retryable = type == IrErrorType.RATE_LIMIT
                || type == IrErrorType.TIMEOUT
                || type == IrErrorType.OVERLOADED;
        return new IrError(type, code, message, retryable, null);
    }

    private static ProtocolException unsupportedHostedType(String type, String context) {
        return ProtocolException.invalidRequest(
                context + " hosted tool type '" + type + "' is not supported by ir-v1");
    }

    private void requireStateCapabilities(IrState state) {
        if (state.previousResponseId() != null) {
            capabilities.require(Protocol.OPENAI_RESPONSES,
                    Capability.STATE_PREVIOUS_RESPONSE_ID, "responses request");
        }
        if (state.store() != null) {
            capabilities.require(Protocol.OPENAI_RESPONSES,
                    Capability.STATE_STORE, "responses request");
        }
        if (state.background() != null) {
            capabilities.require(Protocol.OPENAI_RESPONSES,
                    Capability.STATE_BACKGROUND, "responses request");
        }
    }

    private void writeState(JsonGenerator out, IrState state) {
        if (state == null || state.isEmpty()) {
            return;
        }
        if (state.previousResponseId() != null) {
            out.writeStringProperty("previous_response_id", state.previousResponseId());
        }
        if (state.store() != null) {
            out.writeBooleanProperty("store", state.store());
        }
        if (state.background() != null) {
            out.writeBooleanProperty("background", state.background());
        }
    }

    private static void writeMessage(JsonGenerator out, IrMessage message) {
        switch (message.role()) {
            case USER, SYSTEM, DEVELOPER -> writeMessageItem(
                    out, message.role().name().toLowerCase(java.util.Locale.ROOT),
                    message.content(), false);
            case ASSISTANT -> writeAssistantItems(out, message.content());
            case TOOL -> {
                for (IrContentBlock block : message.content()) {
                    if (!(block instanceof IrContentBlock.ToolResultBlock result)) {
                        throw ProtocolException.invalidRequest(
                                "responses tool messages require tool_result blocks");
                    }
                    List<JsonText> segments = new ArrayList<>(result.content().size());
                    for (IrContentBlock nested : result.content()) {
                        if (nested instanceof IrContentBlock.TextBlock text) {
                            segments.add(text.jsonText());
                        } else {
                            throw ProtocolException.invalidRequest(
                                    "responses function_call_output only supports text");
                        }
                    }
                    out.writeStartObject();
                    out.writeStringProperty("type", "function_call_output");
                    out.writeStringProperty("call_id", result.toolCallId());
                    out.writeName("output");
                    JsonText.writeConcatenated(segments, out);
                    out.writeEndObject();
                }
            }
        }
    }

    private static void writeMessageItem(
            JsonGenerator out,
            String role,
            List<IrContentBlock> blocks,
            boolean assistant
    ) {
        out.writeStartObject();
        out.writeStringProperty("type", "message");
        out.writeStringProperty("role", role);
        out.writeArrayPropertyStart("content");
        for (IrContentBlock block : blocks) {
            writeContentPart(out, block, assistant);
        }
        out.writeEndArray();
        out.writeEndObject();
    }

    private static void writeContentPart(
            JsonGenerator out,
            IrContentBlock block,
            boolean assistant
    ) {
        out.writeStartObject();
        switch (block) {
            case IrContentBlock.TextBlock text -> {
                out.writeStringProperty("type", assistant ? "output_text" : "input_text");
                text.jsonText().writePropertyTo("text", out);
                if (assistant) {
                    out.writeArrayPropertyStart("annotations");
                    out.writeEndArray();
                }
            }
            case IrContentBlock.ImageBlock image -> {
                out.writeStringProperty("type", "input_image");
                switch (image.source()) {
                    case IrMediaSource.Base64 base64 -> out.writeStringProperty("image_url",
                            "data:" + base64.mediaType() + ";base64," + base64.data());
                    case IrMediaSource.Url url -> out.writeStringProperty("image_url", url.url());
                    case IrMediaSource.FileId fileId ->
                            out.writeStringProperty("file_id", fileId.fileId());
                }
                if (image.detail() != null) {
                    out.writeStringProperty("detail", image.detail());
                }
            }
            case IrContentBlock.FileBlock file -> {
                if (!(file.source() instanceof IrMediaSource.FileId fileId)) {
                    throw ProtocolException.invalidRequest(
                            "responses input_file requires a file_id source");
                }
                out.writeStringProperty("type", "input_file");
                out.writeStringProperty("file_id", fileId.fileId());
                if (file.filename() != null) {
                    out.writeStringProperty("filename", file.filename());
                }
            }
            case IrContentBlock.RefusalBlock refusal -> {
                out.writeStringProperty("type", "refusal");
                out.writeStringProperty("refusal", refusal.refusal());
            }
            default -> throw ProtocolException.invalidRequest(
                    "responses input does not support " + block.type());
        }
        out.writeEndObject();
    }

    private static void writeAssistantItems(JsonGenerator out, List<IrContentBlock> blocks) {
        List<IrContentBlock> content = new ArrayList<>();
        for (IrContentBlock block : blocks) {
            if (block instanceof IrContentBlock.TextBlock
                    || block instanceof IrContentBlock.RefusalBlock) {
                content.add(block);
                continue;
            }
            if (!content.isEmpty()) {
                writeMessageItem(out, "assistant", content, true);
                content.clear();
            }
            switch (block) {
                case IrContentBlock.ToolCallBlock toolCall -> {
                    out.writeStartObject();
                    out.writeStringProperty("type", "function_call");
                    out.writeStringProperty("call_id", toolCall.id());
                    out.writeStringProperty("name", toolCall.name());
                    out.writeStringProperty("arguments", JsonSupport.write(toolCall.arguments()));
                    out.writeEndObject();
                }
                case IrContentBlock.ThinkingBlock thinking -> writeReasoningItem(out, thinking);
                default -> throw ProtocolException.invalidRequest(
                        "responses assistant items do not support " + block.type());
            }
        }
        if (!content.isEmpty()) {
            writeMessageItem(out, "assistant", content, true);
        }
    }

    private static void writeReasoningItem(JsonGenerator out, IrContentBlock.ThinkingBlock thinking) {
        if (!(thinking.replay() instanceof IrThinkingReplay.OpenAiResponses replay)) {
            throw ProtocolException.invalidRequest(
                    "responses reasoning replay requires OpenAI Responses replay data");
        }
        out.writeStartObject();
        out.writeStringProperty("type", "reasoning");
        out.writeStringProperty("id", replay.id());
        out.writeArrayPropertyStart("summary");
        for (String value : replay.summary()) {
            out.writeStartObject();
            out.writeStringProperty("type", "summary_text");
            out.writeStringProperty("text", value);
            out.writeEndObject();
        }
        out.writeEndArray();
        if (replay.content() != null) {
            out.writeArrayPropertyStart("content");
            for (String value : replay.content()) {
                out.writeStartObject();
                out.writeStringProperty("type", "reasoning_text");
                out.writeStringProperty("text", value);
                out.writeEndObject();
            }
            out.writeEndArray();
        }
        if (replay.encryptedContent() != null) {
            out.writeStringProperty("encrypted_content", replay.encryptedContent());
        }
        if (replay.status() != null) {
            out.writeStringProperty("status", replay.status());
        }
        out.writeEndObject();
    }

    private static void writeTool(IrTool tool, JsonGenerator out) {
        out.writeStartObject();
        out.writeStringProperty("type", "function");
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
    }

    private static void writeToolChoice(IrToolChoice choice, JsonGenerator out) {
        switch (choice) {
            case IrToolChoice.Auto ignored -> out.writeString("auto");
            case IrToolChoice.None ignored -> out.writeString("none");
            case IrToolChoice.Required ignored -> out.writeString("required");
            case IrToolChoice.Named named -> {
                out.writeStartObject();
                out.writeStringProperty("type", "function");
                out.writeStringProperty("name", named.name());
                out.writeEndObject();
            }
        }
    }

    private static ObjectNode writeMessageItem(
            String role,
            List<IrContentBlock> blocks,
            boolean assistant
    ) {
        ObjectNode item = JsonSupport.objectNode();
        item.put("type", "message");
        item.put("role", role);
        ArrayNode content = item.putArray("content");
        for (IrContentBlock block : blocks) {
            content.add(writeContentPart(block, assistant));
        }
        return item;
    }

    private static ObjectNode writeContentPart(IrContentBlock block, boolean assistant) {
        ObjectNode part = JsonSupport.objectNode();
        switch (block) {
            case IrContentBlock.TextBlock text -> {
                part.put("type", assistant ? "output_text" : "input_text");
                part.put("text", text.text());
                if (assistant) {
                    part.putArray("annotations");
                }
            }
            case IrContentBlock.ImageBlock image -> {
                part.put("type", "input_image");
                switch (image.source()) {
                    case IrMediaSource.Base64 base64 -> part.put("image_url",
                            "data:" + base64.mediaType() + ";base64," + base64.data());
                    case IrMediaSource.Url url -> part.put("image_url", url.url());
                    case IrMediaSource.FileId fileId -> part.put("file_id", fileId.fileId());
                }
                if (image.detail() != null) {
                    part.put("detail", image.detail());
                }
            }
            case IrContentBlock.FileBlock file -> {
                part.put("type", "input_file");
                if (!(file.source() instanceof IrMediaSource.FileId fileId)) {
                    throw ProtocolException.invalidRequest(
                            "responses input_file requires a file_id source");
                }
                part.put("file_id", fileId.fileId());
                if (file.filename() != null) {
                    part.put("filename", file.filename());
                }
            }
            case IrContentBlock.RefusalBlock refusal -> {
                part.put("type", "refusal");
                part.put("refusal", refusal.refusal());
            }
            default -> throw ProtocolException.invalidRequest(
                    "responses input does not support " + block.type());
        }
        return part;
    }

    private static ObjectNode writeFunctionCallItem(IrContentBlock.ToolCallBlock toolCall) {
        ObjectNode item = JsonSupport.objectNode();
        item.put("type", "function_call");
        item.put("call_id", toolCall.id());
        item.put("name", toolCall.name());
        item.put("arguments", JsonSupport.write(toolCall.arguments()));
        return item;
    }

    private static ObjectNode writeReasoningItem(IrContentBlock.ThinkingBlock thinking) {
        if (!(thinking.replay() instanceof IrThinkingReplay.OpenAiResponses replay)) {
            throw ProtocolException.invalidRequest(
                    "responses reasoning replay requires OpenAI Responses replay data");
        }
        ObjectNode item = JsonSupport.objectNode();
        item.put("type", "reasoning");
        item.put("id", replay.id());
        writeReasoningParts(item.putArray("summary"), replay.summary(), "summary_text");
        if (replay.content() != null) {
            writeReasoningParts(item.putArray("content"), replay.content(), "reasoning_text");
        }
        if (replay.encryptedContent() != null) {
            item.put("encrypted_content", replay.encryptedContent());
        }
        if (replay.status() != null) {
            item.put("status", replay.status());
        }
        return item;
    }

    private static void writeReasoningParts(ArrayNode parts, List<String> text, String type) {
        for (String value : text) {
            parts.addObject().put("type", type).put("text", value);
        }
    }

    private static ObjectNode writeOutputReasoningItem(
            IrContentBlock.ThinkingBlock thinking, String generatedId
    ) {
        if (thinking.replay() == null) {
            thinking = IrContentBlock.ThinkingBlock.responses(new IrThinkingReplay.OpenAiResponses(
                    generatedId, List.of(thinking.thinking()), null, null, "completed"));
        }
        return writeReasoningItem(thinking);
    }

    private static ObjectNode writeUsage(IrUsage usage) {
        ObjectNode out = JsonSupport.objectNode();
        out.put("input_tokens", usage.inputTokens());
        out.put("output_tokens", usage.outputTokens());
        out.put("total_tokens", usage.totalTokens());
        if (usage.cacheReadTokens() > 0) {
            out.set("input_tokens_details",
                    JsonSupport.objectNode().put("cached_tokens", usage.cacheReadTokens()));
        }
        if (usage.reasoningTokens() > 0) {
            out.set("output_tokens_details",
                    JsonSupport.objectNode().put(
                            "reasoning_tokens", usage.reasoningTokens()));
        }
        return out;
    }

    private static String responseStatus(IrFinishReason finishReason) {
        return finishReason == IrFinishReason.LENGTH
                || finishReason == IrFinishReason.CONTENT_FILTER
                ? "incomplete" : "completed";
    }

    private static void writeResponseOutput(ArrayNode output, IrResponse response) {
        writeAssistantItems(output, response.content(), response.id());
    }

    private static void writeAssistantItems(
            ArrayNode output, List<IrContentBlock> blocks, String responseId
    ) {
        List<IrContentBlock> content = new ArrayList<>();
        int messageIndex = 0;
        int toolIndex = 0;
        int reasoningIndex = 0;
        for (IrContentBlock block : blocks) {
            if (block instanceof IrContentBlock.TextBlock
                    || block instanceof IrContentBlock.RefusalBlock) {
                content.add(block);
                continue;
            }
            if (!content.isEmpty()) {
                appendAssistantMessage(output, content, responseId, messageIndex++);
                content.clear();
            }
            switch (block) {
                case IrContentBlock.ToolCallBlock toolCall -> {
                    ObjectNode item = writeFunctionCallItem(toolCall);
                    if (responseId != null) {
                        item.put("id", "fc_" + toolIndex++);
                        item.put("status", "completed");
                    }
                    output.add(item);
                }
                case IrContentBlock.ThinkingBlock thinking -> output.add(responseId == null
                        ? writeReasoningItem(thinking)
                        : writeOutputReasoningItem(thinking, "rs_" + reasoningIndex++));
                default -> throw ProtocolException.invalidRequest(
                        "responses assistant items do not support " + block.type());
            }
        }
        if (!content.isEmpty()) {
            appendAssistantMessage(output, content, responseId, messageIndex);
        }
    }

    private static void appendAssistantMessage(
            ArrayNode output, List<IrContentBlock> content, String responseId, int index
    ) {
        ObjectNode message = writeMessageItem("assistant", content, true);
        if (responseId != null) {
            message.put("id", "msg_" + responseId + (index == 0 ? "" : "_" + index));
            message.put("status", "completed");
        }
        output.add(message);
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

    private static Boolean optionalNullableBoolean(JsonNode node, String field, String context) {
        JsonNode value = node.get(field);
        if (value == null || value.isNull()) {
            return null;
        }
        if (!value.isBoolean()) {
            throw ProtocolException.invalidRequest(
                    context + " field '" + field + "' must be a boolean");
        }
        return value.asBoolean();
    }

    private static final class OpenBlock {
        private final int irIndex;
        private final int outputIndex;
        private final int contentIndex;
        private final IrContentType type;
        private boolean open = true;

        private OpenBlock(int irIndex, int outputIndex, int contentIndex, IrContentType type) {
            this.irIndex = irIndex;
            this.outputIndex = outputIndex;
            this.contentIndex = contentIndex;
            this.type = type;
        }
    }

    private static final int RV_BIT_TYPE = 1 << 0;
    private static final int RV_BIT_ITEM_ID = 1 << 1;
    private static final int RV_BIT_OUTPUT_INDEX = 1 << 2;
    private static final int RV_BIT_CONTENT_INDEX = 1 << 3;
    private static final int RV_BIT_SUMMARY_INDEX = 1 << 4;
    private static final int RV_BIT_DELTA = 1 << 5;
    private static final int RV_BIT_PART = 1 << 6;
    private static final int RV_BIT_ITEM = 1 << 7;
    private static final int RV_BIT_RESPONSE = 1 << 8;
    private static final int RV_BIT_CODE = 1 << 9;
    private static final int RV_BIT_MESSAGE = 1 << 10;
    private static final int RV_BIT_PARAM = 1 << 11;

    private static final int RV_MASK_RESPONSE_EVENT = RV_BIT_TYPE | RV_BIT_RESPONSE;
    private static final int RV_MASK_OUTPUT_ITEM = RV_BIT_TYPE | RV_BIT_OUTPUT_INDEX | RV_BIT_ITEM;
    private static final int RV_MASK_CONTENT_PART =
            RV_BIT_TYPE | RV_BIT_ITEM_ID | RV_BIT_OUTPUT_INDEX | RV_BIT_CONTENT_INDEX | RV_BIT_PART;
    private static final int RV_MASK_TEXT_OR_REFUSAL_DELTA =
            RV_BIT_TYPE | RV_BIT_ITEM_ID | RV_BIT_OUTPUT_INDEX | RV_BIT_CONTENT_INDEX | RV_BIT_DELTA;
    private static final int RV_MASK_REASONING_DELTA =
            RV_BIT_TYPE | RV_BIT_ITEM_ID | RV_BIT_OUTPUT_INDEX | RV_BIT_SUMMARY_INDEX | RV_BIT_DELTA;
    private static final int RV_MASK_FUNCTION_ARGS_DELTA =
            RV_BIT_TYPE | RV_BIT_ITEM_ID | RV_BIT_OUTPUT_INDEX | RV_BIT_DELTA;
    private static final int RV_MASK_ERROR =
            RV_BIT_TYPE | RV_BIT_CODE | RV_BIT_MESSAGE | RV_BIT_PARAM;

    private final class ResponsesStreamReader implements ProtocolStreamReader {

        private final List<OpenBlock> openBlocks = new ArrayList<>(4);
        private boolean started;
        private boolean messageStarted;
        private boolean terminal;
        private int nextBlockIndex;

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
                        "responses stream emitted an event after terminal event");
            }
            try (Utf8JsonCursor cursor = new Utf8JsonCursor(utf8Data, offset, length)) {
                if (cursor.nextToken() == null) {
                    throw ProtocolException.invalidRequest("JSON body must not be empty");
                }
                cursor.requireObject("responses stream event");

                int seenFields = 0;
                String type = null;
                boolean hasOutputIndex = false;
                int outputIndex = 0;
                boolean hasContentIndex = false;
                int contentIndex = 0;
                String delta = null;

                // Stream-parsed part fields (for content_part.added / content_part.done)
                boolean hasPart = false;
                boolean partIsObject = false;
                int partMask = 0;
                String partType = null;
                String partUnknownField = null;

                // Lifecycle-only sub-objects (1x per item/response, never on token deltas)
                JsonNode itemNode = null;
                JsonNode responseNode = null;

                // Error event fields
                String errorCode = null;
                String errorMessage = null;
                String errorParam = null;

                while (cursor.nextToken() != JsonToken.END_OBJECT) {
                    String field = cursor.currentName();
                    cursor.nextToken();
                    switch (field) {
                        case "type" -> {
                            seenFields |= RV_BIT_TYPE;
                            type = cursor.readRequiredString("responses stream event", "type");
                        }
                        case "item_id" -> {
                            seenFields |= RV_BIT_ITEM_ID;
                            cursor.skipValue();
                        }
                        case "output_index" -> {
                            seenFields |= RV_BIT_OUTPUT_INDEX;
                            outputIndex = cursor.readRequiredInt(
                                    "responses stream event", "output_index");
                            hasOutputIndex = true;
                        }
                        case "content_index" -> {
                            seenFields |= RV_BIT_CONTENT_INDEX;
                            contentIndex = cursor.readRequiredInt(
                                    "responses stream event", "content_index");
                            hasContentIndex = true;
                        }
                        case "summary_index" -> {
                            seenFields |= RV_BIT_SUMMARY_INDEX;
                            cursor.skipValue();
                        }
                        case "delta" -> {
                            seenFields |= RV_BIT_DELTA;
                            delta = cursor.readRequiredString("responses stream event", "delta");
                        }
                        case "part" -> {
                            seenFields |= RV_BIT_PART;
                            if (cursor.currentToken() == JsonToken.VALUE_NULL) {
                                hasPart = false;
                            } else if (cursor.currentToken() == JsonToken.START_OBJECT) {
                                hasPart = true;
                                partIsObject = true;
                                while (cursor.nextToken() != JsonToken.END_OBJECT) {
                                    String pf = cursor.currentName();
                                    cursor.nextToken();
                                    switch (pf) {
                                        case "type" -> {
                                            partMask |= RPART_BIT_TYPE;
                                            partType = cursor.readNullableString(
                                                    "responses content part", "type");
                                        }
                                        case "text" -> {
                                            partMask |= RPART_BIT_TEXT;
                                            cursor.skipValue();
                                        }
                                        case "annotations" -> {
                                            partMask |= RPART_BIT_ANNOTATIONS;
                                            cursor.skipValue();
                                        }
                                        case "refusal" -> {
                                            partMask |= RPART_BIT_REFUSAL;
                                            cursor.skipValue();
                                        }
                                        default -> {
                                            partUnknownField = pf;
                                            cursor.skipValue();
                                        }
                                    }
                                }
                            } else {
                                hasPart = true;
                                partIsObject = false;
                                cursor.skipValue();
                            }
                        }
                        case "item" -> {
                            seenFields |= RV_BIT_ITEM;
                            itemNode = cursor.readTree();
                        }
                        case "response" -> {
                            seenFields |= RV_BIT_RESPONSE;
                            responseNode = cursor.readTree();
                        }
                        case "code" -> {
                            seenFields |= RV_BIT_CODE;
                            errorCode = cursor.readNullableString(
                                    "responses error event", "code");
                        }
                        case "message" -> {
                            seenFields |= RV_BIT_MESSAGE;
                            errorMessage = cursor.readNullableString(
                                    "responses error event", "message");
                        }
                        case "param" -> {
                            seenFields |= RV_BIT_PARAM;
                            errorParam = cursor.readNullableString(
                                    "responses error event", "param");
                        }
                        default -> throw ProtocolException.invalidRequest(
                                "responses stream event contains unknown field '" + field + "'");
                    }
                }

                if (type == null) {
                    throw ProtocolException.invalidRequest(
                            "responses stream event requires field 'type'");
                }

                switch (type) {
                    case "response.created" -> {
                        requireMask(seenFields, RV_MASK_RESPONSE_EVENT, "responses created");
                        readCreated(responseNode, sink);
                    }
                    case "response.in_progress" ->
                            requireMask(seenFields, RV_MASK_RESPONSE_EVENT, "responses in_progress");
                    case "response.output_item.added" -> {
                        requireMask(seenFields, RV_MASK_OUTPUT_ITEM,
                                "responses output_item.added");
                        if (!hasOutputIndex) {
                            throw ProtocolException.invalidRequest(
                                    "responses output_item.added requires field 'output_index'");
                        }
                        readOutputItemAdded(outputIndex, itemNode, sink);
                    }
                    case "response.content_part.added" -> {
                        requireMask(seenFields, RV_MASK_CONTENT_PART,
                                "responses content_part.added");
                        if (!hasOutputIndex) {
                            throw ProtocolException.invalidRequest(
                                    "responses content_part.added requires field 'output_index'");
                        }
                        if (!hasContentIndex) {
                            throw ProtocolException.invalidRequest(
                                    "responses content_part.added requires field 'content_index'");
                        }
                        if (!hasPart) {
                            throw ProtocolException.invalidRequest(
                                    "responses content_part.added requires field 'part'");
                        }
                        if (!partIsObject) {
                            throw ProtocolException.invalidRequest(
                                    "responses content part must be a JSON object");
                        }
                        if (partType == null) {
                            throw ProtocolException.invalidRequest(
                                    "responses content part requires field 'type'");
                        }
                        if (partUnknownField != null) {
                            throw ProtocolException.invalidRequest(
                                    "responses content part contains unknown field '"
                                            + partUnknownField + "'");
                        }
                        IrContentType irType = switch (partType) {
                            case "output_text" -> {
                                requireMask(partMask, RPART_MASK_OUTPUT_TEXT,
                                        "responses output_text part");
                                yield TEXT;
                            }
                            case "refusal" -> {
                                requireMask(partMask, RPART_MASK_REFUSAL,
                                        "responses refusal part");
                                yield REFUSAL;
                            }
                            default -> throw ProtocolException.invalidRequest(
                                    "responses content part has unsupported type '"
                                            + partType + "'");
                        };
                        OpenBlock block = open(outputIndex, contentIndex, irType);
                        sink.accept(new IrStreamEvent.ContentBlockStart(block.irIndex, irType));
                    }
                    case "response.output_text.delta" -> {
                        requireMask(seenFields, RV_MASK_TEXT_OR_REFUSAL_DELTA,
                                "responses output_text.delta");
                        OpenBlock block = requireBlock(hasOutputIndex, outputIndex,
                                hasContentIndex ? contentIndex : 0,
                                TEXT, "responses output_text.delta");
                        if (delta == null) {
                            throw ProtocolException.invalidRequest(
                                    "responses output_text.delta requires field 'delta'");
                        }
                        sink.accept(new IrStreamEvent.ContentBlockDelta(
                                block.irIndex, TEXT, delta));
                    }
                    case "response.refusal.delta" -> {
                        requireMask(seenFields, RV_MASK_TEXT_OR_REFUSAL_DELTA,
                                "responses refusal.delta");
                        OpenBlock block = requireBlock(hasOutputIndex, outputIndex,
                                hasContentIndex ? contentIndex : 0,
                                REFUSAL, "responses refusal.delta");
                        if (delta == null) {
                            throw ProtocolException.invalidRequest(
                                    "responses refusal.delta requires field 'delta'");
                        }
                        sink.accept(new IrStreamEvent.ContentBlockDelta(
                                block.irIndex, REFUSAL, delta));
                    }
                    case "response.reasoning_summary_text.delta",
                         "response.reasoning_text.delta" -> {
                        requireMask(seenFields, RV_MASK_REASONING_DELTA,
                                "responses reasoning delta");
                        OpenBlock block = requireBlock(hasOutputIndex, outputIndex,
                                hasContentIndex ? contentIndex : 0,
                                THINKING, "responses reasoning delta");
                        if (delta == null) {
                            throw ProtocolException.invalidRequest(
                                    "responses reasoning delta requires field 'delta'");
                        }
                        sink.accept(new IrStreamEvent.ContentBlockDelta(
                                block.irIndex, THINKING, delta));
                    }
                    case "response.function_call_arguments.delta" -> {
                        requireMask(seenFields, RV_MASK_FUNCTION_ARGS_DELTA,
                                "responses function arguments delta");
                        OpenBlock block = requireBlock(hasOutputIndex, outputIndex,
                                hasContentIndex ? contentIndex : 0,
                                TOOL_CALL, "responses function arguments delta");
                        if (delta == null) {
                            throw ProtocolException.invalidRequest(
                                    "responses function arguments delta requires field 'delta'");
                        }
                        sink.accept(new IrStreamEvent.ToolInputDelta(block.irIndex, delta));
                    }
                    case "response.content_part.done" -> {
                        requireMask(seenFields, RV_MASK_CONTENT_PART,
                                "responses content_part.done");
                        if (!hasOutputIndex) {
                            throw ProtocolException.invalidRequest(
                                    "responses content_part.done requires field 'output_index'");
                        }
                        if (!hasContentIndex) {
                            throw ProtocolException.invalidRequest(
                                    "responses content_part.done requires field 'content_index'");
                        }
                        OpenBlock block = removeBlock(outputIndex, contentIndex);
                        if (block != null && block.open) {
                            block.open = false;
                            sink.accept(new IrStreamEvent.ContentBlockStop(block.irIndex));
                        }
                    }
                    case "response.output_item.done" -> {
                        requireMask(seenFields, RV_MASK_OUTPUT_ITEM,
                                "responses output_item.done");
                        if (!hasOutputIndex) {
                            throw ProtocolException.invalidRequest(
                                    "responses output_item.done requires field 'output_index'");
                        }
                        readOutputItemDone(outputIndex, itemNode, sink);
                    }
                    case "response.completed" -> {
                        requireMask(seenFields, RV_MASK_RESPONSE_EVENT, "responses completed");
                        readCompleted(responseNode, false, sink);
                    }
                    case "response.incomplete" -> {
                        requireMask(seenFields, RV_MASK_RESPONSE_EVENT, "responses incomplete");
                        readCompleted(responseNode, true, sink);
                    }
                    case "response.failed" -> {
                        requireMask(seenFields, RV_MASK_RESPONSE_EVENT, "responses failed");
                        readFailed(responseNode, sink);
                    }
                    case "error" -> {
                        requireMask(seenFields, RV_MASK_ERROR, "responses error event");
                        ObjectNode errorEvent = JsonSupport.objectNode();
                        errorEvent.put("type", "error");
                        if (errorCode != null) {
                            errorEvent.put("code", errorCode);
                        }
                        if (errorMessage != null) {
                            errorEvent.put("message", errorMessage);
                        }
                        if (errorParam != null) {
                            errorEvent.put("param", errorParam);
                        }
                        terminal = true;
                        sink.accept(new IrStreamEvent.ErrorEvent(readError(errorEvent)));
                    }
                    default -> throw ProtocolException.invalidRequest(
                            "responses stream has unsupported event type '" + type + "'");
                }
            }
        }

        private void readCreated(JsonNode response, Consumer<IrStreamEvent> sink) {
            if (response == null || response.isNull()) {
                throw ProtocolException.invalidRequest(
                        "responses created requires field 'response'");
            }
            JsonFields.requireOnly(response, "responses created response", RESPONSE_FIELDS);
            String id = JsonFields.requireString(
                    response, "id", "responses created response");
            String model = JsonFields.requireString(
                    response, "model", "responses created response");
            long createdAt = JsonFields.requireInt(
                    response, "created_at", "responses created response");
            started = true;
            sink.accept(new IrStreamEvent.ResponseStart(id, model, createdAt));
        }

        private void readOutputItemAdded(
                int outputIndex,
                JsonNode item,
                Consumer<IrStreamEvent> sink
        ) {
            if (item == null || item.isNull()) {
                throw ProtocolException.invalidRequest(
                        "responses output_item.added requires field 'item'");
            }
            JsonFields.requireObject(item, "responses output item");
            String type = JsonFields.requireString(item, "type", "responses output item");
            switch (type) {
                case "message" -> {
                    JsonFields.requireOnly(item, "responses message item",
                            OUTPUT_MESSAGE_FIELDS);
                    String id = JsonFields.requireString(
                            item, "id", "responses message item");
                    messageStarted = true;
                    sink.accept(new IrStreamEvent.MessageStart(id, IrRole.ASSISTANT));
                }
                case "function_call" -> {
                    JsonFields.requireOnly(item, "responses function_call item",
                            OUTPUT_FUNCTION_CALL_FIELDS);
                    OpenBlock block = open(outputIndex, 0, TOOL_CALL);
                    sink.accept(new IrStreamEvent.ContentBlockStart(
                            block.irIndex,
                            TOOL_CALL,
                            JsonFields.requireString(
                                    item, "call_id", "responses function_call item"),
                            JsonFields.requireString(
                                    item, "name", "responses function_call item")));
                }
                case "reasoning" -> {
                    JsonFields.requireOnly(item, "responses reasoning item",
                            OUTPUT_REASONING_FIELDS);
                    OpenBlock block = open(outputIndex, 0, THINKING);
                    sink.accept(new IrStreamEvent.ContentBlockStart(
                            block.irIndex, THINKING, null, null,
                            ((IrContentBlock.ThinkingBlock) readReasoningItem(
                                    item, "responses reasoning item").content().getFirst())
                                    .replay()));
                }
                default -> throw unsupportedHostedType(type, "responses output item");
            }
        }

        private void readOutputItemDone(
                int outputIndex,
                JsonNode item,
                Consumer<IrStreamEvent> sink
        ) {
            if (item == null || item.isNull()) {
                throw ProtocolException.invalidRequest(
                        "responses output_item.done requires field 'item'");
            }
            if ("reasoning".equals(JsonFields.requireString(item, "type", "responses output item"))) {
                OpenBlock block = findBlock(outputIndex, 0);
                if (block == null || block.type != THINKING || !block.open) {
                    throw ProtocolException.invalidRequest(
                            "reasoning completion has no open block");
                }
                sink.accept(new IrStreamEvent.ThinkingBlockCompleted(block.irIndex,
                        (IrContentBlock.ThinkingBlock) readReasoningItem(
                                item, "responses reasoning item").content().getFirst()));
            }
            closeOutput(outputIndex, sink);
        }

        private void readCompleted(
                JsonNode response,
                boolean incomplete,
                Consumer<IrStreamEvent> sink
        ) {
            if (response == null || response.isNull()) {
                throw ProtocolException.invalidRequest(
                        (incomplete ? "responses incomplete" : "responses completed")
                                + " requires field 'response'");
            }
            IrResponse parsed = readResponse(response);
            closeAll(sink);
            sink.accept(new IrStreamEvent.UsageEvent(parsed.usage()));
            sink.accept(new IrStreamEvent.ResponseCompleted(parsed.finishReason()));
            terminal = true;
        }

        private void readFailed(JsonNode response, Consumer<IrStreamEvent> sink) {
            if (response == null || response.isNull()) {
                throw ProtocolException.invalidRequest(
                        "responses failed requires field 'response'");
            }
            JsonFields.requireOnly(response, "responses failed response", RESPONSE_FIELDS);
            JsonNode error = JsonFields.requireField(
                    response, "error", "responses failed response");
            terminal = true;
            sink.accept(new IrStreamEvent.ErrorEvent(readResponseError(error)));
        }

        private OpenBlock open(int outputIndex, int contentIndex, IrContentType type) {
            OpenBlock existing = findBlock(outputIndex, contentIndex);
            if (existing != null) {
                return existing;
            }
            OpenBlock block = new OpenBlock(nextBlockIndex++, outputIndex, contentIndex, type);
            openBlocks.add(block);
            return block;
        }

        private OpenBlock findBlock(int outputIndex, int contentIndex) {
            for (int i = 0; i < openBlocks.size(); i++) {
                OpenBlock block = openBlocks.get(i);
                if (block.outputIndex == outputIndex && block.contentIndex == contentIndex) {
                    return block;
                }
            }
            return null;
        }

        private OpenBlock removeBlock(int outputIndex, int contentIndex) {
            for (int i = 0; i < openBlocks.size(); i++) {
                OpenBlock block = openBlocks.get(i);
                if (block.outputIndex == outputIndex && block.contentIndex == contentIndex) {
                    return openBlocks.remove(i);
                }
            }
            return null;
        }

        private OpenBlock requireBlock(
                boolean hasOutputIndex,
                int outputIndex,
                int contentIndex,
                IrContentType type,
                String context
        ) {
            if (!hasOutputIndex) {
                throw ProtocolException.invalidRequest(
                        context + " requires field 'output_index'");
            }
            OpenBlock block = findBlock(outputIndex, contentIndex);
            if (block == null || !block.open || block.type != type) {
                throw ProtocolException.invalidRequest(
                        context + " references an unknown content block");
            }
            return block;
        }

        private void closeOutput(int outputIndex, Consumer<IrStreamEvent> sink) {
            for (int i = 0; i < openBlocks.size(); ) {
                OpenBlock block = openBlocks.get(i);
                if (block.outputIndex != outputIndex) {
                    i++;
                    continue;
                }
                openBlocks.remove(i);
                if (block.open) {
                    block.open = false;
                    sink.accept(new IrStreamEvent.ContentBlockStop(block.irIndex));
                }
            }
        }

        private void closeAll(Consumer<IrStreamEvent> sink) {
            if (openBlocks.isEmpty()) {
                return;
            }
            openBlocks.sort((a, b) -> Integer.compare(a.irIndex, b.irIndex));
            for (int i = 0; i < openBlocks.size(); i++) {
                OpenBlock block = openBlocks.get(i);
                if (block.open) {
                    block.open = false;
                    sink.accept(new IrStreamEvent.ContentBlockStop(block.irIndex));
                }
            }
            openBlocks.clear();
        }

        private static void requireMask(int seen, int allowed, String context) {
            if ((seen & ~allowed) != 0) {
                throw ProtocolException.invalidRequest(context + " contains unknown field");
            }
        }
    }

    private static final byte[] SSE_RESPONSE_CREATED =
            SseFrameWriter.eventDataPrefix("response.created");
    private static final byte[] SSE_OUTPUT_ITEM_ADDED =
            SseFrameWriter.eventDataPrefix("response.output_item.added");
    private static final byte[] SSE_CONTENT_PART_ADDED =
            SseFrameWriter.eventDataPrefix("response.content_part.added");
    private static final byte[] SSE_OUTPUT_TEXT_DELTA =
            SseFrameWriter.eventDataPrefix("response.output_text.delta");
    private static final byte[] SSE_REFUSAL_DELTA =
            SseFrameWriter.eventDataPrefix("response.refusal.delta");
    private static final byte[] SSE_REASONING_SUMMARY_DELTA =
            SseFrameWriter.eventDataPrefix("response.reasoning_summary_text.delta");
    private static final byte[] SSE_FUNCTION_ARGS_DELTA =
            SseFrameWriter.eventDataPrefix("response.function_call_arguments.delta");
    private static final byte[] SSE_CONTENT_PART_DONE =
            SseFrameWriter.eventDataPrefix("response.content_part.done");
    private static final byte[] SSE_OUTPUT_ITEM_DONE =
            SseFrameWriter.eventDataPrefix("response.output_item.done");
    private static final byte[] SSE_RESPONSE_COMPLETED =
            SseFrameWriter.eventDataPrefix("response.completed");
    private static final byte[] SSE_RESPONSE_INCOMPLETE =
            SseFrameWriter.eventDataPrefix("response.incomplete");
    private static final byte[] SSE_RESPONSE_FAILED =
            SseFrameWriter.eventDataPrefix("response.failed");

    private final class ResponsesStreamWriter implements ProtocolStreamWriter {

        private final StreamWriteContext context;
        private String id;
        private String model;
        private long createdAt;
        private boolean started;
        private boolean terminal;
        private int nextOutputIndex;
        private Integer messageOutputIndex;
        private int nextContentIndex;
        private int nextToolIndex;
        private int nextReasoningIndex;
        private IrUsage usage;
        private final Map<Integer, OutputBlock> outputBlocks = new LinkedHashMap<>();

        private ResponsesStreamWriter(StreamWriteContext context) {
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
                        "responses writer received an event after terminal event");
            }
            switch (event) {
                case IrStreamEvent.ResponseStart start -> start(start, sseOut);
                case IrStreamEvent.MessageStart ignored -> messageOutputIndex = null;
                case IrStreamEvent.ContentBlockStart start -> contentBlockStart(start, sseOut);
                case IrStreamEvent.ContentBlockDelta delta -> contentBlockDelta(delta, sseOut);
                case IrStreamEvent.ContentBlockStop stop -> contentBlockStop(stop.index(), sseOut);
                case IrStreamEvent.ToolInputDelta delta -> toolInputDelta(delta, sseOut);
                case IrStreamEvent.ThinkingSignatureDelta ignored ->
                        throw ProtocolException.invalidRequest(
                                "responses cannot replay anthropic thinking signatures");
                case IrStreamEvent.ThinkingBlockCompleted completed ->
                        thinkingCompleted(completed, sseOut);
                case IrStreamEvent.UsageEvent usageEvent -> usage = usageEvent.usage();
                case IrStreamEvent.ResponseCompleted completed -> complete(completed, sseOut);
                case IrStreamEvent.ErrorEvent error -> failed(error, sseOut);
            }
        }

        private void start(IrStreamEvent.ResponseStart start, OutputStream sseOut) {
            id = start.id();
            model = start.model();
            createdAt = start.createdAt();
            started = true;
            SseFrameWriter.writeJsonEvent(sseOut, SSE_RESPONSE_CREATED, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "response.created");
                gen.writeObjectPropertyStart("response");
                writeBaseResponseFields(gen, "in_progress");
                gen.writeArrayPropertyStart("output");
                gen.writeEndArray();
                gen.writeEndObject();
                gen.writeEndObject();
            });
        }

        private void contentBlockStart(
                IrStreamEvent.ContentBlockStart start,
                OutputStream sseOut
        ) {
            requireStarted();
            switch (start.type()) {
                case TEXT, REFUSAL -> {
                    if (messageOutputIndex == null) {
                        messageOutputIndex = nextOutputIndex++;
                        nextContentIndex = 0;
                        int msgOutIdx = messageOutputIndex;
                        String msgId = "msg_" + id + "_" + msgOutIdx;
                        SseFrameWriter.writeJsonEvent(sseOut, SSE_OUTPUT_ITEM_ADDED, gen -> {
                            gen.writeStartObject();
                            gen.writeStringProperty("type", "response.output_item.added");
                            gen.writeNumberProperty("output_index", msgOutIdx);
                            gen.writeObjectPropertyStart("item");
                            gen.writeStringProperty("type", "message");
                            gen.writeStringProperty("id", msgId);
                            gen.writeStringProperty("role", "assistant");
                            gen.writeStringProperty("status", "in_progress");
                            gen.writeArrayPropertyStart("content");
                            gen.writeEndArray();
                            gen.writeEndObject();
                            gen.writeEndObject();
                        });
                    }
                    int contentIndex = nextContentIndex++;
                    OutputBlock block = new OutputBlock(
                            start.type(), messageOutputIndex, contentIndex, null, null);
                    block.itemId = "msg_" + id + "_" + messageOutputIndex;
                    outputBlocks.put(start.index(), block);
                    SseFrameWriter.writeJsonEvent(sseOut, SSE_CONTENT_PART_ADDED, gen -> {
                        gen.writeStartObject();
                        gen.writeStringProperty("type", "response.content_part.added");
                        gen.writeStringProperty("item_id", block.itemId);
                        gen.writeNumberProperty("output_index", block.outputIndex);
                        gen.writeNumberProperty("content_index", contentIndex);
                        gen.writeObjectPropertyStart("part");
                        if (start.type() == TEXT) {
                            gen.writeStringProperty("type", "output_text");
                            gen.writeStringProperty("text", "");
                            gen.writeArrayPropertyStart("annotations");
                            gen.writeEndArray();
                        } else {
                            gen.writeStringProperty("type", "refusal");
                            gen.writeStringProperty("refusal", "");
                        }
                        gen.writeEndObject();
                        gen.writeEndObject();
                    });
                }
                case TOOL_CALL -> {
                    messageOutputIndex = null;
                    int outputIndex = nextOutputIndex++;
                    OutputBlock block = new OutputBlock(
                            TOOL_CALL, outputIndex, 0, start.id(), start.name());
                    block.itemId = "fc_" + nextToolIndex++;
                    outputBlocks.put(start.index(), block);
                    SseFrameWriter.writeJsonEvent(sseOut, SSE_OUTPUT_ITEM_ADDED, gen -> {
                        gen.writeStartObject();
                        gen.writeStringProperty("type", "response.output_item.added");
                        gen.writeNumberProperty("output_index", outputIndex);
                        gen.writeObjectPropertyStart("item");
                        gen.writeStringProperty("type", "function_call");
                        gen.writeStringProperty("id", block.itemId);
                        gen.writeStringProperty("call_id", start.id());
                        gen.writeStringProperty("name", start.name());
                        gen.writeStringProperty("arguments", "");
                        gen.writeStringProperty("status", "in_progress");
                        gen.writeEndObject();
                        gen.writeEndObject();
                    });
                }
                case THINKING -> {
                    messageOutputIndex = null;
                    int outputIndex = nextOutputIndex++;
                    if (start.thinkingReplay() != null
                            && !(start.thinkingReplay() instanceof IrThinkingReplay.OpenAiResponses)) {
                        throw ProtocolException.invalidRequest(
                                "responses cannot replay foreign thinking data");
                    }
                    OutputBlock block = new OutputBlock(THINKING, outputIndex, 0, null, null);
                    block.replay = (IrThinkingReplay.OpenAiResponses) start.thinkingReplay();
                    block.itemId = block.replay == null
                            ? "rs_" + nextReasoningIndex++ : block.replay.id();
                    outputBlocks.put(start.index(), block);
                    ObjectNode item = block.replay == null ? JsonSupport.objectNode()
                            : writeReasoningItem(IrContentBlock.ThinkingBlock.responses(block.replay));
                    item.put("type", "reasoning");
                    item.put("id", block.itemId);
                    item.put("status", "in_progress");
                    if (block.replay == null) {
                        item.putArray("summary");
                    }
                    SseFrameWriter.writeJsonEvent(sseOut, SSE_OUTPUT_ITEM_ADDED, gen -> {
                        gen.writeStartObject();
                        gen.writeStringProperty("type", "response.output_item.added");
                        gen.writeNumberProperty("output_index", outputIndex);
                        gen.writeName("item");
                        gen.writeTree(item);
                        gen.writeEndObject();
                    });
                }
                default -> throw ProtocolException.invalidRequest(
                        "responses does not support " + start.type() + " output blocks");
            }
        }

        private void contentBlockDelta(
                IrStreamEvent.ContentBlockDelta delta,
                OutputStream sseOut
        ) {
            requireStarted();
            OutputBlock block = requireBlock(delta.index());
            switch (delta.type()) {
                case TEXT -> {
                    block.text.append(delta.delta());
                    SseFrameWriter.writeJsonEvent(sseOut, SSE_OUTPUT_TEXT_DELTA, gen -> {
                        gen.writeStartObject();
                        gen.writeStringProperty("type", "response.output_text.delta");
                        gen.writeStringProperty("item_id", block.itemId);
                        gen.writeNumberProperty("output_index", block.outputIndex);
                        gen.writeNumberProperty("content_index", block.contentIndex);
                        gen.writeStringProperty("delta", delta.delta());
                        gen.writeEndObject();
                    });
                }
                case REFUSAL -> {
                    block.text.append(delta.delta());
                    SseFrameWriter.writeJsonEvent(sseOut, SSE_REFUSAL_DELTA, gen -> {
                        gen.writeStartObject();
                        gen.writeStringProperty("type", "response.refusal.delta");
                        gen.writeStringProperty("item_id", block.itemId);
                        gen.writeNumberProperty("output_index", block.outputIndex);
                        gen.writeNumberProperty("content_index", block.contentIndex);
                        gen.writeStringProperty("delta", delta.delta());
                        gen.writeEndObject();
                    });
                }
                case THINKING -> {
                    block.thinking.append(delta.delta());
                    SseFrameWriter.writeJsonEvent(sseOut, SSE_REASONING_SUMMARY_DELTA, gen -> {
                        gen.writeStartObject();
                        gen.writeStringProperty("type", "response.reasoning_summary_text.delta");
                        gen.writeStringProperty("item_id", block.itemId);
                        gen.writeNumberProperty("output_index", block.outputIndex);
                        gen.writeNumberProperty("summary_index", 0);
                        gen.writeStringProperty("delta", delta.delta());
                        gen.writeEndObject();
                    });
                }
                default -> throw ProtocolException.invalidRequest(
                        "responses does not support " + delta.type() + " deltas");
            }
        }

        private void toolInputDelta(IrStreamEvent.ToolInputDelta delta, OutputStream sseOut) {
            requireStarted();
            OutputBlock block = requireBlock(delta.index());
            if (block.type != TOOL_CALL) {
                throw ProtocolException.invalidRequest(
                        "responses tool input delta references a non-tool block");
            }
            block.arguments.append(delta.partialJson());
            SseFrameWriter.writeJsonEvent(sseOut, SSE_FUNCTION_ARGS_DELTA, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "response.function_call_arguments.delta");
                gen.writeStringProperty("item_id", block.itemId);
                gen.writeNumberProperty("output_index", block.outputIndex);
                gen.writeStringProperty("delta", delta.partialJson());
                gen.writeEndObject();
            });
        }

        private void contentBlockStop(int blockIndex, OutputStream sseOut) {
            OutputBlock block = requireBlock(blockIndex);
            if (block.stopped || (block.type != TEXT && block.type != REFUSAL)) {
                return;
            }
            block.stopped = true;
            String textValue = block.text.toString();
            SseFrameWriter.writeJsonEvent(sseOut, SSE_CONTENT_PART_DONE, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "response.content_part.done");
                gen.writeStringProperty("item_id", block.itemId);
                gen.writeNumberProperty("output_index", block.outputIndex);
                gen.writeNumberProperty("content_index", block.contentIndex);
                gen.writeObjectPropertyStart("part");
                if (block.type == TEXT) {
                    gen.writeStringProperty("type", "output_text");
                    gen.writeStringProperty("text", textValue);
                    gen.writeArrayPropertyStart("annotations");
                    gen.writeEndArray();
                } else {
                    gen.writeStringProperty("type", "refusal");
                    gen.writeStringProperty("refusal", textValue);
                }
                gen.writeEndObject();
                gen.writeEndObject();
            });
        }

        private void thinkingCompleted(
                IrStreamEvent.ThinkingBlockCompleted completed,
                OutputStream sseOut
        ) {
            OutputBlock block = requireBlock(completed.index());
            if (block.type != THINKING
                    || !(completed.block().replay() instanceof IrThinkingReplay.OpenAiResponses replay)
                    || !replay.id().equals(block.itemId)) {
                throw ProtocolException.invalidRequest(
                        "responses thinking completion has incompatible replay data");
            }
            block.replay = replay;
            block.thinkingCompleted = true;
            ObjectNode reasoningItem = writeReasoningItem(completed.block());
            SseFrameWriter.writeJsonEvent(sseOut, SSE_OUTPUT_ITEM_DONE, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "response.output_item.done");
                gen.writeNumberProperty("output_index", block.outputIndex);
                gen.writeName("item");
                gen.writeTree(reasoningItem);
                gen.writeEndObject();
            });
        }

        private void complete(IrStreamEvent.ResponseCompleted completed, OutputStream sseOut) {
            requireStarted();
            ArrayNode output = JsonSupport.arrayNode();
            writeStreamOutput(output);
            for (int index : outputBlocks.keySet()) {
                contentBlockStop(index, sseOut);
            }
            for (int outputIndex = 0; outputIndex < output.size(); outputIndex++) {
                final int current = outputIndex;
                boolean alreadyDone = false;
                for (OutputBlock block : outputBlocks.values()) {
                    if (block.outputIndex == current && block.thinkingCompleted) {
                        alreadyDone = true;
                        break;
                    }
                }
                if (!alreadyDone) {
                    JsonNode itemNode = output.get(outputIndex);
                    SseFrameWriter.writeJsonEvent(sseOut, SSE_OUTPUT_ITEM_DONE, gen -> {
                        gen.writeStartObject();
                        gen.writeStringProperty("type", "response.output_item.done");
                        gen.writeNumberProperty("output_index", current);
                        gen.writeName("item");
                        gen.writeTree(itemNode);
                        gen.writeEndObject();
                    });
                }
            }
            boolean incomplete = completed.finishReason() == IrFinishReason.LENGTH
                    || completed.finishReason() == IrFinishReason.CONTENT_FILTER;
            byte[] prefix = incomplete ? SSE_RESPONSE_INCOMPLETE : SSE_RESPONSE_COMPLETED;
            String eventName = incomplete ? "response.incomplete" : "response.completed";
            String status = responseStatus(completed.finishReason());
            ObjectNode usageNode = usage == null ? null : writeUsage(usage);
            SseFrameWriter.writeJsonEvent(sseOut, prefix, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", eventName);
                gen.writeObjectPropertyStart("response");
                writeBaseResponseFields(gen, status);
                gen.writeName("output");
                gen.writeTree(output);
                if (usageNode != null) {
                    gen.writeName("usage");
                    gen.writeTree(usageNode);
                }
                if (completed.finishReason() == IrFinishReason.LENGTH) {
                    gen.writeObjectPropertyStart("incomplete_details");
                    gen.writeStringProperty("reason", "max_output_tokens");
                    gen.writeEndObject();
                } else if (completed.finishReason() == IrFinishReason.CONTENT_FILTER) {
                    gen.writeObjectPropertyStart("incomplete_details");
                    gen.writeStringProperty("reason", "content_filter");
                    gen.writeEndObject();
                }
                gen.writeEndObject();
                gen.writeEndObject();
            });
            terminal = true;
        }

        private void failed(IrStreamEvent.ErrorEvent error, OutputStream sseOut) {
            terminal = true;
            String code = error.error().code() == null
                    ? error.error().type().name().toLowerCase() : error.error().code();
            SseFrameWriter.writeJsonEvent(sseOut, SSE_RESPONSE_FAILED, gen -> {
                gen.writeStartObject();
                gen.writeStringProperty("type", "response.failed");
                gen.writeObjectPropertyStart("response");
                writeBaseResponseFields(gen, "failed");
                gen.writeObjectPropertyStart("error");
                gen.writeStringProperty("code", code);
                gen.writeStringProperty("message", error.error().message());
                gen.writeEndObject();
                gen.writeEndObject();
                gen.writeEndObject();
            });
        }

        private void writeBaseResponseFields(JsonGenerator gen, String status) {
            if (id == null) {
                gen.writeNullProperty("id");
            } else {
                gen.writeStringProperty("id", id);
            }
            gen.writeStringProperty("object", "response");
            gen.writeNumberProperty("created_at", createdAt);
            String resolvedModel = model == null ? context.model() : model;
            if (resolvedModel == null) {
                gen.writeNullProperty("model");
            } else {
                gen.writeStringProperty("model", resolvedModel);
            }
            gen.writeStringProperty("status", status);
        }

        private void writeStreamOutput(ArrayNode output) {
            Map<Integer, ObjectNode> items = new LinkedHashMap<>();
            for (OutputBlock block : outputBlocks.values()) {
                if (block.type == TEXT || block.type == REFUSAL) {
                    ObjectNode message = items.computeIfAbsent(block.outputIndex, ignored -> {
                        ObjectNode item = JsonSupport.objectNode();
                        item.put("type", "message");
                        item.put("id", block.itemId);
                        item.put("status", "completed");
                        item.put("role", "assistant");
                        item.putArray("content");
                        return item;
                    });
                    ((ArrayNode) message.get("content")).add(writeContentPart(block.type == TEXT
                            ? new IrContentBlock.TextBlock(block.text.toString())
                            : new IrContentBlock.RefusalBlock(block.text.toString()), true));
                } else if (block.type == TOOL_CALL) {
                    ObjectNode item = JsonSupport.objectNode();
                    item.put("type", "function_call");
                    item.put("id", block.itemId);
                    item.put("call_id", block.callId);
                    item.put("name", block.name);
                    item.put("arguments", block.arguments.toString());
                    item.put("status", "completed");
                    items.put(block.outputIndex, item);
                } else if (block.type == THINKING) {
                    if (block.replay != null && !block.thinkingCompleted) {
                        throw ProtocolException.invalidRequest(
                                "responses reasoning requires final replay data before completion");
                    }
                    items.put(block.outputIndex, block.replay == null
                            ? writeOutputReasoningItem(new IrContentBlock.ThinkingBlock(
                                    block.thinking.toString(), null), block.itemId)
                            : writeReasoningItem(IrContentBlock.ThinkingBlock.responses(block.replay)));
                }
            }
            items.values().forEach(output::add);
        }

        private void requireStarted() {
            if (!started) {
                throw ProtocolException.invalidRequest(
                        "responses stream writer requires ResponseStart first");
            }
        }

        private OutputBlock requireBlock(int irIndex) {
            OutputBlock block = outputBlocks.get(irIndex);
            if (block == null) {
                throw ProtocolException.invalidRequest(
                        "responses stream writer references unknown block " + irIndex);
            }
            return block;
        }
    }

    private static final class OutputBlock {
        private final IrContentType type;
        private final int outputIndex;
        private final int contentIndex;
        private final String callId;
        private final String name;
        private final StringBuilder arguments = new StringBuilder();
        private final StringBuilder text = new StringBuilder();
        private boolean stopped;
        private final StringBuilder thinking = new StringBuilder();
        private String itemId;
        private IrThinkingReplay.OpenAiResponses replay;
        private boolean thinkingCompleted;

        private OutputBlock(
                IrContentType type,
                int outputIndex,
                int contentIndex,
                String callId,
                String name
        ) {
            this.type = type;
            this.outputIndex = outputIndex;
            this.contentIndex = contentIndex;
            this.callId = callId;
            this.name = name;
        }
    }
}
