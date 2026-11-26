package protocol

import (
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func encodeAnthropicRequest(req *Request, dst []byte) ([]byte, error) {
	if hasOpenAIResponsesPhase(req.Messages) {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in anthropic_messages")
	}
	for _, message := range req.Messages {
		if hasOpenAIResponsesAnnotations(message.Content) {
			return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in anthropic_messages")
		}
	}
	if hasOpenAIResponsesRequestOptions(req.OpenAIResponsesOptions) {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses request options cannot be represented in anthropic_messages")
	}
	msgs, err := req.MessagesWithInstructions()
	if err != nil {
		return nil, err
	}

	var sysBlocks []RawText
	var systemContent []ContentBlock
	var systemHasCacheControl bool
	var conv []Message
	for _, m := range msgs {
		switch m.Role {
		case RoleDeveloper:
			return nil, NewUnsupportedCapabilityError("developer role is not supported on anthropic_messages")
		case RoleSystem:
			for _, b := range m.Content {
				if b.Type == ContentText {
					sysBlocks = append(sysBlocks, b.Text)
					systemContent = append(systemContent, b)
					if b.AnthropicCacheControl != nil {
						systemHasCacheControl = true
					}
				} else if b.AnthropicCacheControl != nil {
					return nil, NewUnsupportedCapabilityError("Anthropic system cache control requires text blocks")
				}
			}
		default:
			for _, b := range m.Content {
				if b.Type == ContentThinking && b.Replay.Source != ThinkingSourceAnthropic {
					return nil, NewInvalidRequestError("thinking block without anthropic signature replay cannot be sent to anthropic_messages", "messages")
				}
				if b.Type == ContentRefusal {
					return nil, NewUnsupportedCapabilityError("refusal blocks are not supported on anthropic_messages")
				}
			}
			conv = append(conv, m)
		}
	}

	grouped := GroupToolTurns(conv)

	dst = append(dst, '{')
	comma := false
	commaPtr := &comma

	dst = commaPrefix(dst, commaPtr)
	dst = append(dst, `"model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, req.Model)

	maxTok := 4096
	if req.MaxTokens != nil {
		maxTok = *req.MaxTokens
	}
	dst = commaPrefix(dst, commaPtr)
	dst = append(dst, `"max_tokens":`...)
	dst = strconv.AppendInt(dst, int64(maxTok), 10)

	if len(sysBlocks) > 0 {
		dst = commaPrefix(dst, commaPtr)
		if !systemHasCacheControl {
			dst = append(dst, `"system":`...)
			dst = jsonx.WriteConcatJSONString(dst, sysBlocks...)
		} else {
			dst = append(dst, `"system":[`...)
			for i, block := range systemContent {
				if i > 0 {
					dst = append(dst, ',')
				}
				var blockErr error
				dst, blockErr = encodeAnthropicBlock(dst, block)
				if blockErr != nil {
					return nil, blockErr
				}
			}
			dst = append(dst, ']')
		}
	}

	dst = commaPrefix(dst, commaPtr)
	dst = append(dst, `"messages":[`...)
	for i, m := range grouped {
		if i > 0 {
			dst = append(dst, ',')
		}
		roleStr := "user"
		if m.Role == RoleAssistant {
			roleStr = "assistant"
		}
		dst = append(dst, `{"role":"`...)
		dst = append(dst, roleStr...)
		dst = append(dst, `","content":[`...)
		for j, b := range m.Content {
			if j > 0 {
				dst = append(dst, ',')
			}
			var bErr error
			dst, bErr = encodeAnthropicBlock(dst, b)
			if bErr != nil {
				return nil, bErr
			}
		}
		dst = append(dst, `]}`...)
	}
	dst = append(dst, ']')

	if req.Stream {
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"stream":true`...)
	}
	dst = appendOptionalFloatField(dst, commaPtr, "temperature", req.Temperature)
	dst = appendOptionalFloatField(dst, commaPtr, "top_p", req.TopP)
	if len(req.Stop) > 0 {
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"stop_sequences":[`...)
		for i, s := range req.Stop {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = jsonx.AppendEscapedJSONString(dst, s)
		}
		dst = append(dst, ']')
	}
	if req.AnthropicOptions != nil {
		for _, option := range []struct {
			name string
			raw  []byte
		}{
			{name: "cache_control", raw: req.AnthropicOptions.CacheControl},
			{name: "thinking", raw: req.AnthropicOptions.Thinking},
			{name: "metadata", raw: req.AnthropicOptions.Metadata},
			{name: "output_config", raw: req.AnthropicOptions.OutputConfig},
		} {
			var optionErr error
			dst, optionErr = appendRawJSONObjectField(dst, commaPtr, option.name, option.raw)
			if optionErr != nil {
				return nil, optionErr
			}
		}
	}

	if len(req.Tools) > 0 {
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"tools":[`...)
		for i, t := range req.Tools {
			if i > 0 {
				dst = append(dst, ',')
			}
			if t.Type != ToolFunction && len(t.RawConfig) > 0 {
				dst = append(dst, t.RawConfig...)
				continue
			}
			switch t.Type {
			case ToolFunction:
				dst = append(dst, `{"name":`...)
				dst = jsonx.AppendEscapedJSONString(dst, t.Name)
				if t.Description != "" {
					dst = append(dst, `,"description":`...)
					dst = jsonx.AppendEscapedJSONString(dst, t.Description)
				}
				dst = append(dst, `,"input_schema":`...)
				if len(t.Parameters) > 0 {
					dst = append(dst, t.Parameters...)
				} else {
					dst = append(dst, `{"type":"object"}`...)
				}
				if t.Strict != nil {
					dst = append(dst, `,"strict":`...)
					dst = strconv.AppendBool(dst, *t.Strict)
				}
				if t.AnthropicOptions != nil {
					for _, option := range []struct {
						name string
						raw  []byte
					}{
						{name: "cache_control", raw: t.AnthropicOptions.CacheControl},
						{name: "input_examples", raw: t.AnthropicOptions.InputExamples},
						{name: "eager_input_streaming", raw: t.AnthropicOptions.EagerInputStreaming},
					} {
						var optionErr error
						dst, optionErr = appendRawJSONField(dst, commaPtr, option.name, option.raw)
						if optionErr != nil {
							return nil, optionErr
						}
					}
				}
				dst = append(dst, '}')
			case ToolWebSearch:
				dst = append(dst, `{"type":"web_search_20250305","name":"web_search"}`...)
			case ToolComputerUse:
				dst = append(dst, `{"type":"computer_20250124","name":"computer"}`...)
			case ToolCodeInterpreter:
				dst = append(dst, `{"type":"code_execution_20250522","name":"code_execution"}`...)
			case ToolFileSearch:
				return nil, NewUnsupportedCapabilityError("hosted file_search is not supported on anthropic_messages")
			}
		}
		dst = append(dst, ']')
	}

	if req.ToolChoice.Mode != ToolChoiceUnset || (req.ParallelToolCalls != nil && !*req.ParallelToolCalls) {
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"tool_choice":{`...)
		tcMode := "auto"
		switch req.ToolChoice.Mode {
		case ToolChoiceNone:
			tcMode = "none"
		case ToolChoiceRequired:
			tcMode = "any"
		case ToolChoiceTool:
			tcMode = "tool"
		}
		dst = append(dst, `"type":"`...)
		dst = append(dst, tcMode...)
		dst = append(dst, '"')
		if req.ToolChoice.Mode == ToolChoiceTool {
			dst = append(dst, `,"name":`...)
			dst = jsonx.AppendEscapedJSONString(dst, req.ToolChoice.Name)
		}
		if req.ParallelToolCalls != nil && !*req.ParallelToolCalls && req.ToolChoice.Mode != ToolChoiceNone {
			dst = append(dst, `,"disable_parallel_tool_use":true`...)
		}
		dst = append(dst, '}')
	}

	dst = append(dst, '}')
	return dst, nil
}

func encodeAnthropicBlock(dst []byte, b ContentBlock) ([]byte, error) {
	if b.AnthropicCitations != nil && b.Type != ContentText {
		return nil, NewInvalidRequestError("citations are only supported on text blocks", "citations")
	}
	var err error
	switch b.Type {
	case ContentText:
		dst = append(dst, `{"type":"text","text":`...)
		dst = b.Text.WriteJSONString(dst)
		dst, err = appendAnthropicCitations(dst, b)
		if err != nil {
			return nil, err
		}
		dst, err = appendAnthropicBlockOptions(dst, b)
		if err != nil {
			return nil, err
		}
		dst = append(dst, '}')
	case ContentImage:
		dst = append(dst, `{"type":"image","source":`...)
		dst = appendAnthropicMediaSource(dst, b.Media)
		dst, err = appendAnthropicBlockOptions(dst, b)
		if err != nil {
			return nil, err
		}
		dst = append(dst, '}')
	case ContentFile:
		dst = append(dst, `{"type":"document","source":`...)
		dst = appendAnthropicMediaSource(dst, b.Media)
		dst, err = appendAnthropicBlockOptions(dst, b)
		if err != nil {
			return nil, err
		}
		dst = append(dst, '}')
	case ContentToolCall:
		if b.ToolCallID == "" || b.ToolName == "" {
			return nil, NewInvalidRequestError("tool_use requires non-empty id and name", "messages")
		}
		arguments, err := parseJSONObjectBytes(b.Arguments)
		if err != nil {
			return nil, err
		}
		dst = append(dst, `{"type":"tool_use","id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, b.ToolCallID)
		dst = append(dst, `,"name":`...)
		dst = jsonx.AppendEscapedJSONString(dst, b.ToolName)
		dst = append(dst, `,"input":`...)
		dst = append(dst, arguments...)
		dst, err = appendAnthropicBlockOptions(dst, b)
		if err != nil {
			return nil, err
		}
		dst = append(dst, '}')
	case ContentToolResult:
		if b.ToolCallID == "" {
			return nil, NewInvalidRequestError("tool_result requires non-empty tool_use_id", "messages")
		}
		dst = append(dst, `{"type":"tool_result","tool_use_id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, b.ToolCallID)
		if b.IsError {
			dst = append(dst, `,"is_error":true`...)
		}
		dst = append(dst, `,"content":[`...)
		for i, sub := range b.SubBlocks {
			if i > 0 {
				dst = append(dst, ',')
			}
			var sErr error
			dst, sErr = encodeAnthropicBlock(dst, sub)
			if sErr != nil {
				return nil, sErr
			}
		}
		dst = append(dst, ']')
		dst, err = appendAnthropicBlockOptions(dst, b)
		if err != nil {
			return nil, err
		}
		dst = append(dst, '}')
	case ContentThinking:
		if b.Replay.Redacted {
			dst = append(dst, `{"type":"redacted_thinking","data":`...)
			dst = jsonx.AppendEscapedJSONString(dst, b.Replay.RedactedData)
			dst, err = appendAnthropicBlockOptions(dst, b)
			if err != nil {
				return nil, err
			}
			dst = append(dst, '}')
			break
		}
		if b.Replay.Signature == "" {
			return nil, NewInvalidRequestError("thinking requires a non-empty signature", "messages")
		}
		dst = append(dst, `{"type":"thinking","thinking":`...)
		dst = jsonx.AppendEscapedJSONString(dst, b.Thinking)
		dst = append(dst, `,"signature":`...)
		dst = jsonx.AppendEscapedJSONString(dst, b.Replay.Signature)
		dst, err = appendAnthropicBlockOptions(dst, b)
		if err != nil {
			return nil, err
		}
		dst = append(dst, '}')
	case ContentRefusal:
		return nil, NewUnsupportedCapabilityError("refusal blocks are not supported on anthropic_messages")
	}
	return dst, nil
}

func appendAnthropicBlockOptions(dst []byte, block ContentBlock) ([]byte, error) {
	comma := true
	return appendRawJSONObjectField(dst, &comma, "cache_control", block.AnthropicCacheControl)
}

func appendAnthropicCitations(dst []byte, block ContentBlock) ([]byte, error) {
	if block.AnthropicCitations == nil {
		return dst, nil
	}
	cursor := jsonx.NewCursor(block.AnthropicCitations)
	first, ok := cursor.Peek()
	if !ok || first != '[' {
		return nil, NewInvalidRequestError("citations must be an array", "citations")
	}
	comma := true
	return appendRawJSONField(dst, &comma, "citations", block.AnthropicCitations)
}

func appendAnthropicMediaSource(dst []byte, m MediaSource) []byte {
	if m.Kind == MediaURL {
		dst = append(dst, `{"type":"url","url":`...)
		dst = jsonx.AppendEscapedJSONString(dst, m.URL)
		dst = append(dst, '}')
		return dst
	}
	mime := m.MIMEType
	if mime == "" {
		mime = "image/png"
	}
	dst = append(dst, `{"type":"base64","media_type":`...)
	dst = jsonx.AppendEscapedJSONString(dst, mime)
	dst = append(dst, `,"data":`...)
	dst = jsonx.AppendEscapedJSONString(dst, m.Data)
	dst = append(dst, '}')
	return dst
}
