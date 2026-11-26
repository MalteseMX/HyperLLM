package protocol

import (
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func encodeOpenAIChatRequest(req *Request, dst []byte) ([]byte, error) {
	if hasOpenAIResponsesPhase(req.Messages) {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in openai_chat")
	}
	for _, message := range req.Messages {
		if hasOpenAIResponsesAnnotations(message.Content) {
			return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in openai_chat")
		}
		if hasAnthropicCitations(message.Content) {
			return nil, NewUnsupportedCapabilityError("Anthropic text citations cannot be represented in openai_chat")
		}
		if hasAnthropicBlockOptions(message.Content) {
			return nil, NewUnsupportedCapabilityError("Anthropic content-block cache control cannot be represented in openai_chat")
		}
	}
	if hasOpenAIResponsesRequestOptions(req.OpenAIResponsesOptions) {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses request options cannot be represented in openai_chat")
	}
	if hasAnthropicRequestOptions(req.AnthropicOptions) {
		return nil, NewUnsupportedCapabilityError("Anthropic request options cannot be represented in openai_chat")
	}
	msgs, err := req.MessagesWithInstructions()
	if err != nil {
		return nil, err
	}
	for _, t := range req.Tools {
		if hasAnthropicToolOptions(t.AnthropicOptions) {
			return nil, NewUnsupportedCapabilityError("Anthropic tool options cannot be represented in openai_chat")
		}
		if t.Type != ToolFunction {
			return nil, NewUnsupportedCapabilityError("hosted tools are not supported on openai_chat")
		}
	}
	dst = append(dst, '{')
	comma := false
	commaPrefixPtr := &comma

	dst = commaPrefix(dst, commaPrefixPtr)
	dst = append(dst, `"model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, req.Model)

	dst = commaPrefix(dst, commaPrefixPtr)
	dst = append(dst, `"messages":[`...)
	firstMsg := true
	for _, orig := range msgs {
		for _, m := range SplitToolResults(orig) {
			var encErr error
			dst, encErr = encodeChatMessage(dst, &firstMsg, m)
			if encErr != nil {
				return nil, encErr
			}
		}
	}
	dst = append(dst, ']')

	if req.Stream {
		dst = commaPrefix(dst, commaPrefixPtr)
		dst = append(dst, `"stream":true`...)
		if req.IncludeUsage {
			dst = commaPrefix(dst, commaPrefixPtr)
			dst = append(dst, `"stream_options":{"include_usage":true}`...)
		}
	}
	dst = appendOptionalIntField(dst, commaPrefixPtr, "max_tokens", req.MaxTokens)
	dst = appendOptionalFloatField(dst, commaPrefixPtr, "temperature", req.Temperature)
	dst = appendOptionalFloatField(dst, commaPrefixPtr, "top_p", req.TopP)
	if len(req.Stop) > 0 {
		dst = commaPrefix(dst, commaPrefixPtr)
		dst = append(dst, `"stop":[`...)
		for i, s := range req.Stop {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = jsonx.AppendEscapedJSONString(dst, s)
		}
		dst = append(dst, ']')
	}
	if len(req.Tools) > 0 {
		dst = commaPrefix(dst, commaPrefixPtr)
		dst = append(dst, `"tools":[`...)
		for i, t := range req.Tools {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = append(dst, `{"type":"function","function":{"name":`...)
			dst = jsonx.AppendEscapedJSONString(dst, t.Name)
			if t.Description != "" {
				dst = append(dst, `,"description":`...)
				dst = jsonx.AppendEscapedJSONString(dst, t.Description)
			}
			if len(t.Parameters) > 0 {
				dst = append(dst, `,"parameters":`...)
				dst = append(dst, t.Parameters...)
			}
			if t.Strict != nil {
				dst = append(dst, `,"strict":`...)
				dst = strconv.AppendBool(dst, *t.Strict)
			}
			dst = append(dst, `}}`...)
		}
		dst = append(dst, ']')
	}
	switch req.ToolChoice.Mode {
	case ToolChoiceAuto:
		dst = commaPrefix(dst, commaPrefixPtr)
		dst = append(dst, `"tool_choice":"auto"`...)
	case ToolChoiceNone:
		dst = commaPrefix(dst, commaPrefixPtr)
		dst = append(dst, `"tool_choice":"none"`...)
	case ToolChoiceRequired:
		dst = commaPrefix(dst, commaPrefixPtr)
		dst = append(dst, `"tool_choice":"required"`...)
	case ToolChoiceTool:
		dst = commaPrefix(dst, commaPrefixPtr)
		dst = append(dst, `"tool_choice":{"type":"function","function":{"name":`...)
		dst = jsonx.AppendEscapedJSONString(dst, req.ToolChoice.Name)
		dst = append(dst, `}}`...)
	}
	dst = appendOptionalBoolField(dst, commaPrefixPtr, "parallel_tool_calls", req.ParallelToolCalls)

	dst = append(dst, '}')
	return dst, nil
}

func encodeChatMessage(dst []byte, first *bool, m Message) ([]byte, error) {
	if !*first {
		dst = append(dst, ',')
	}
	*first = false

	roleStr := "user"
	switch m.Role {
	case RoleSystem:
		roleStr = "system"
	case RoleDeveloper:
		roleStr = "developer"
	case RoleUser:
		roleStr = "user"
	case RoleAssistant:
		roleStr = "assistant"
	case RoleTool:
		tr := m.Content[0]
		dst = append(dst, `{"role":"tool","tool_call_id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, tr.ToolCallID)
		dst = append(dst, `,"content":`...)
		dst = appendTextOnlyResult(dst, tr)
		dst = append(dst, '}')
		return dst, nil
	}

	for _, b := range m.Content {
		switch b.Type {
		case ContentFile:
			return nil, NewUnsupportedCapabilityError("file block is not supported on openai_chat")
		case ContentThinking:
			return nil, NewUnsupportedCapabilityError("thinking block is not supported on openai_chat")
		}
	}

	dst = append(dst, `{"role":"`...)
	dst = append(dst, roleStr...)
	dst = append(dst, '"')

	if m.Role == RoleAssistant {
		var textSegs, refusalSegs []RawText
		var toolCalls []ContentBlock
		for _, b := range m.Content {
			switch b.Type {
			case ContentText:
				textSegs = append(textSegs, b.Text)
			case ContentRefusal:
				refusalSegs = append(refusalSegs, b.Text)
			case ContentToolCall:
				toolCalls = append(toolCalls, b)
			}
		}
		if len(textSegs) > 0 {
			dst = append(dst, `,"content":`...)
			dst = jsonx.WriteConcatJSONString(dst, textSegs...)
		} else {
			dst = append(dst, `,"content":null`...)
		}
		if len(refusalSegs) > 0 {
			dst = append(dst, `,"refusal":`...)
			dst = jsonx.WriteConcatJSONString(dst, refusalSegs...)
		}
		if len(toolCalls) > 0 {
			dst = append(dst, `,"tool_calls":[`...)
			for i, tc := range toolCalls {
				if i > 0 {
					dst = append(dst, ',')
				}
				dst = append(dst, `{"id":`...)
				dst = jsonx.AppendEscapedJSONString(dst, tc.ToolCallID)
				dst = append(dst, `,"type":"function","function":{"name":`...)
				dst = jsonx.AppendEscapedJSONString(dst, tc.ToolName)
				dst = append(dst, `,"arguments":`...)
				dst = appendToolArgumentsJSONString(dst, tc.Arguments)
				dst = append(dst, `}}`...)
			}
			dst = append(dst, ']')
		}
		dst = append(dst, '}')
		return dst, nil
	}

	// system / developer / user
	allText := true
	for _, b := range m.Content {
		if b.Type != ContentText {
			allText = false
			break
		}
	}
	if allText {
		segs := make([]RawText, 0, len(m.Content))
		for _, b := range m.Content {
			segs = append(segs, b.Text)
		}
		dst = append(dst, `,"content":`...)
		dst = jsonx.WriteConcatJSONString(dst, segs...)
	} else {
		dst = append(dst, `,"content":[`...)
		for i, b := range m.Content {
			if i > 0 {
				dst = append(dst, ',')
			}
			switch b.Type {
			case ContentText:
				dst = append(dst, `{"type":"text","text":`...)
				dst = b.Text.WriteJSONString(dst)
				dst = append(dst, '}')
			case ContentImage:
				dst = append(dst, `{"type":"image_url","image_url":{"url":`...)
				dst = appendDataURL(dst, b.Media)
				if b.Detail != "" {
					dst = append(dst, `,"detail":`...)
					dst = jsonx.AppendEscapedJSONString(dst, b.Detail)
				}
				dst = append(dst, `}}`...)
			case ContentRefusal:
				dst = append(dst, `{"type":"refusal","refusal":`...)
				dst = b.Text.WriteJSONString(dst)
				dst = append(dst, '}')
			}
		}
		dst = append(dst, ']')
	}
	dst = append(dst, '}')
	return dst, nil
}
