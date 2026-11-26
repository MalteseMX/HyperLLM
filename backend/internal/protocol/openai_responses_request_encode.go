package protocol

import (
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func encodeOpenAIResponsesRequest(req *Request, dst []byte) ([]byte, error) {
	for _, message := range req.Messages {
		if err := validateResponsesAnnotations(message.Content); err != nil {
			return nil, err
		}
		if hasOpenAIResponsesAnnotations(message.Content) {
			if message.Role != RoleAssistant {
				return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations are only preserved for assistant output text")
			}
		}
		if hasAnthropicCitations(message.Content) {
			return nil, NewUnsupportedCapabilityError("Anthropic text citations cannot be represented in openai_responses")
		}
		if hasAnthropicBlockOptions(message.Content) {
			return nil, NewUnsupportedCapabilityError("Anthropic content-block cache control cannot be represented in openai_responses")
		}
	}
	if hasAnthropicRequestOptions(req.AnthropicOptions) {
		return nil, NewUnsupportedCapabilityError("Anthropic request options cannot be represented in openai_responses")
	}
	for _, m := range req.Messages {
		for _, b := range m.Content {
			if b.Type == ContentThinking && b.Replay.Source != ThinkingSourceOpenAIResponses {
				return nil, NewInvalidRequestError("thinking block without openai_responses replay cannot be sent to openai_responses", "input")
			}
		}
	}

	dst = append(dst, '{')
	comma := false
	commaPtr := &comma

	dst = commaPrefix(dst, commaPtr)
	dst = append(dst, `"model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, req.Model)

	if req.Instructions != nil {
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"instructions":`...)
		dst = jsonx.AppendEscapedJSONString(dst, *req.Instructions)
	}

	dst = commaPrefix(dst, commaPtr)
	dst = append(dst, `"input":[`...)
	firstItem := true
	for _, orig := range req.Messages {
		for _, m := range SplitToolResults(orig) {
			var encErr error
			dst, encErr = encodeResponsesInputMessage(dst, &firstItem, m)
			if encErr != nil {
				return nil, encErr
			}
		}
	}
	dst = append(dst, ']')

	if req.Stream {
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"stream":true`...)
	}
	dst = appendOptionalIntField(dst, commaPtr, "max_output_tokens", req.MaxTokens)
	dst = appendOptionalFloatField(dst, commaPtr, "temperature", req.Temperature)
	dst = appendOptionalFloatField(dst, commaPtr, "top_p", req.TopP)
	if req.OpenAIResponsesOptions != nil {
		options := req.OpenAIResponsesOptions
		fields := [...]struct {
			name string
			raw  []byte
		}{
			{"include", options.Include},
			{"reasoning", options.Reasoning},
			{"text", options.Text},
			{"service_tier", options.ServiceTier},
			{"prompt_cache_key", options.PromptCacheKey},
			{"prompt_cache_options", options.PromptCacheOptions},
			{"client_metadata", options.ClientMetadata},
			{"stream_options", options.StreamOptions},
			{"metadata", options.Metadata},
			{"safety_identifier", options.SafetyIdentifier},
			{"prompt_cache_retention", options.PromptCacheRetention},
			{"truncation", options.Truncation},
		}
		var optionErr error
		for _, field := range fields {
			dst, optionErr = appendRawJSONField(dst, commaPtr, field.name, field.raw)
			if optionErr != nil {
				return nil, optionErr
			}
		}
	}

	if len(req.Tools) > 0 {
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"tools":[`...)
		for i, t := range req.Tools {
			if hasAnthropicToolOptions(t.AnthropicOptions) {
				return nil, NewUnsupportedCapabilityError("Anthropic tool options cannot be represented in openai_responses")
			}
			if i > 0 {
				dst = append(dst, ',')
			}
			if t.Type != ToolFunction && len(t.RawConfig) > 0 {
				dst = append(dst, t.RawConfig...)
				continue
			}
			dst = append(dst, `{"type":"`...)
			switch t.Type {
			case ToolFunction:
				dst = append(dst, `function","name":`...)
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
			case ToolWebSearch:
				dst = append(dst, `web_search_preview"`...)
			case ToolFileSearch:
				dst = append(dst, `file_search"`...)
			case ToolComputerUse:
				dst = append(dst, `computer_use_preview"`...)
			case ToolCodeInterpreter:
				dst = append(dst, `code_interpreter"`...)
			}
			dst = append(dst, '}')
		}
		dst = append(dst, ']')
	}

	switch req.ToolChoice.Mode {
	case ToolChoiceAuto:
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"tool_choice":"auto"`...)
	case ToolChoiceNone:
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"tool_choice":"none"`...)
	case ToolChoiceRequired:
		dst = commaPrefix(dst, commaPtr)
		dst = append(dst, `"tool_choice":"required"`...)
	case ToolChoiceTool:
		dst = commaPrefix(dst, commaPrefixPtr(commaPtr))
		dst = append(dst, `"tool_choice":{"type":"function","name":`...)
		dst = jsonx.AppendEscapedJSONString(dst, req.ToolChoice.Name)
		dst = append(dst, '}')
	}
	dst = appendOptionalBoolField(dst, commaPtr, "parallel_tool_calls", req.ParallelToolCalls)
	dst = commaPrefix(dst, commaPtr)
	dst = append(dst, `"store":false`...)
	dst = appendOptionalBoolField(dst, commaPtr, "background", req.State.Background)

	dst = append(dst, '}')
	return dst, nil
}

func commaPrefixPtr(p *bool) *bool { return p }

func encodeResponsesInputMessage(dst []byte, first *bool, m Message) ([]byte, error) {
	switch m.Role {
	case RoleTool:
		tr := m.Content[0]
		if !*first {
			dst = append(dst, ',')
		}
		*first = false
		dst = append(dst, `{"type":"function_call_output","call_id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, tr.ToolCallID)
		dst = append(dst, `,"output":`...)
		dst = appendTextOnlyResult(dst, tr)
		dst = append(dst, '}')
		return dst, nil
	case RoleAssistant:
		items := ProjectResponsesOutputItems(m.Content, "")
		for i := range items {
			if items[i].Kind == ResponsesItemMessage && items[i].Phase == "" {
				items[i].Phase = m.OpenAIResponsesPhase
			}
		}
		for _, item := range items {
			if !*first {
				dst = append(dst, ',')
			}
			*first = false
			dst = appendResponsesOutputItemJSON(dst, item)
		}
		return dst, nil
	default:
		roleStr := "user"
		switch m.Role {
		case RoleSystem:
			roleStr = "system"
		case RoleDeveloper:
			roleStr = "developer"
		}
		if !*first {
			dst = append(dst, ',')
		}
		*first = false
		dst = append(dst, `{"type":"message","role":"`...)
		dst = append(dst, roleStr...)
		dst = append(dst, `","content":[`...)
		for i, b := range m.Content {
			if i > 0 {
				dst = append(dst, ',')
			}
			switch b.Type {
			case ContentText:
				dst = append(dst, `{"type":"input_text","text":`...)
				dst = b.Text.WriteJSONString(dst)
				dst = append(dst, '}')
			case ContentImage:
				dst = append(dst, `{"type":"input_image","image_url":`...)
				dst = appendDataURL(dst, b.Media)
				if b.Detail != "" {
					dst = append(dst, `,"detail":`...)
					dst = jsonx.AppendEscapedJSONString(dst, b.Detail)
				}
				dst = append(dst, '}')
			case ContentFile:
				dst = append(dst, `{"type":"input_file"`...)
				if b.Media.Kind == MediaURL {
					dst = append(dst, `,"file_url":`...)
					dst = jsonx.AppendEscapedJSONString(dst, b.Media.URL)
				} else {
					dst = append(dst, `,"file_data":`...)
					dst = appendDataURL(dst, b.Media)
				}
				if b.Filename != "" {
					dst = append(dst, `,"filename":`...)
					dst = jsonx.AppendEscapedJSONString(dst, b.Filename)
				}
				dst = append(dst, '}')
			}
		}
		dst = append(dst, `]}`...)
		return dst, nil
	}
}

func appendResponsesOutputItemJSON(dst []byte, item ResponsesOutputItem) []byte {
	switch item.Kind {
	case ResponsesItemReasoning:
		r := item.Block.Replay
		dst = append(dst, `{"type":"reasoning","id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, item.ItemID)
		if r.Status != "" {
			dst = append(dst, `,"status":`...)
			dst = jsonx.AppendEscapedJSONString(dst, r.Status)
		}
		dst = append(dst, `,"summary":[`...)
		for i, s := range r.Summary {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = append(dst, `{"type":"summary_text","text":`...)
			dst = jsonx.AppendEscapedJSONString(dst, s)
			dst = append(dst, '}')
		}
		dst = append(dst, ']')
		if r.Content != nil {
			dst = append(dst, `,"content":[`...)
			for i, s := range r.Content {
				if i > 0 {
					dst = append(dst, ',')
				}
				dst = append(dst, `{"type":"reasoning_text","text":`...)
				dst = jsonx.AppendEscapedJSONString(dst, s)
				dst = append(dst, '}')
			}
			dst = append(dst, ']')
		}
		if r.EncryptedContent != "" {
			dst = append(dst, `,"encrypted_content":`...)
			dst = jsonx.AppendEscapedJSONString(dst, r.EncryptedContent)
		}
		dst = append(dst, '}')
		return dst
	case ResponsesItemMessage:
		dst = append(dst, `{"type":"message","id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, item.ItemID)
		dst = append(dst, `,"status":"completed","role":"assistant"`...)
		if item.Phase != "" {
			dst = append(dst, `,"phase":`...)
			dst = jsonx.AppendEscapedJSONString(dst, item.Phase)
		}
		dst = append(dst, `,"content":[`...)
		for i, p := range item.Parts {
			if i > 0 {
				dst = append(dst, ',')
			}
			if p.Type == ContentRefusal {
				dst = append(dst, `{"type":"refusal","refusal":`...)
				dst = p.Text.WriteJSONString(dst)
				dst = append(dst, '}')
			} else {
				dst = append(dst, `{"type":"output_text","text":`...)
				dst = p.Text.WriteJSONString(dst)
				dst = append(dst, `,"annotations":`...)
				if p.OpenAIResponsesAnnotations == nil {
					dst = append(dst, "[]"...)
				} else {
					dst = append(dst, p.OpenAIResponsesAnnotations...)
				}
				dst = append(dst, '}')
			}
		}
		dst = append(dst, `]}`...)
		return dst
	case ResponsesItemFunctionCall:
		dst = append(dst, `{"type":"function_call","id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, item.ItemID)
		dst = append(dst, `,"call_id":`...)
		dst = jsonx.AppendEscapedJSONString(dst, item.Block.ToolCallID)
		dst = append(dst, `,"name":`...)
		dst = jsonx.AppendEscapedJSONString(dst, item.Block.ToolName)
		dst = append(dst, `,"arguments":`...)
		dst = appendToolArgumentsJSONString(dst, item.Block.Arguments)
		dst = append(dst, `,"status":"completed"}`...)
		return dst
	default:
		return dst
	}
}
