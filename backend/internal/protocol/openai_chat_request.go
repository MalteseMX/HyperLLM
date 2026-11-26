package protocol

import (
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func decodeOpenAIChatRequest(body []byte) (*Request, error) {
	cur := jsonx.NewCursor(body)
	req := &Request{}
	var seen uint32
	const (
		reqModel = 1 << 0
		reqMsgs  = 1 << 1
	)

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "model":
			seen |= reqModel
			v, e := cur.ReadString()
			req.Model = v
			return e
		case "messages":
			seen |= reqMsgs
			return cur.ReadArray(func(_ int) error {
				m, e := decodeChatMessage(&cur)
				if e != nil {
					return e
				}
				req.Messages = append(req.Messages, m)
				return nil
			})
		case "stream":
			v, e := cur.ReadBool()
			req.Stream = v
			return e
		case "stream_options":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(okKey []byte) error {
				switch string(okKey) {
				case "include_usage":
					v, e := cur.ReadBool()
					req.IncludeUsage = v
					return e
				default:
					return NewInvalidRequestError("unknown field "+string(okKey)+" in stream_options", "stream_options")
				}
			})
		case "max_tokens", "max_completion_tokens":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadInt()
			if e != nil {
				return e
			}
			if string(key) == "max_tokens" || req.MaxTokens == nil {
				req.MaxTokens = &v
			}
			return nil
		case "temperature":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadFloat64()
			req.Temperature = &v
			return e
		case "top_p":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadFloat64()
			req.TopP = &v
			return e
		case "stop":
			if cur.TryConsumeNull() {
				return nil
			}
			b, ok := cur.Peek()
			if !ok {
				return NewInvalidRequestError("unexpected EOF in stop", "stop")
			}
			if b == '"' {
				s, e := cur.ReadString()
				req.Stop = []string{s}
				return e
			}
			return cur.ReadArray(func(_ int) error {
				s, e := cur.ReadString()
				if e == nil {
					req.Stop = append(req.Stop, s)
				}
				return e
			})
		case "tools":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadArray(func(_ int) error {
				t, e := decodeChatTool(&cur)
				if e != nil {
					return e
				}
				req.Tools = append(req.Tools, t)
				return nil
			})
		case "tool_choice":
			if cur.TryConsumeNull() {
				return nil
			}
			tc, e := decodeChatToolChoice(&cur)
			req.ToolChoice = tc
			return e
		case "parallel_tool_calls":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadBool()
			req.ParallelToolCalls = &v
			return e
		default:
			return NewInvalidRequestError("unknown field "+string(key), string(key))
		}
	})
	if err != nil {
		return nil, mapParseErr(err)
	}
	if err := cur.ExpectEOF(); err != nil {
		return nil, mapParseErr(err)
	}
	if (seen & (reqModel | reqMsgs)) != (reqModel | reqMsgs) {
		return nil, NewInvalidRequestError("model and messages are required", "model")
	}
	return req, nil
}

func decodeChatMessage(cur *jsonx.Cursor) (Message, error) {
	var roleStr string
	var sawRole bool
	var contentBlocks []ContentBlock
	var refusalText *RawText
	var toolCalls []ContentBlock
	var toolCallID string
	var hasContent bool

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "role":
			sawRole = true
			v, e := cur.ReadString()
			roleStr = v
			return e
		case "name":
			return cur.SkipValue()
		case "tool_call_id":
			v, e := cur.ReadString()
			toolCallID = v
			return e
		case "refusal":
			if cur.TryConsumeNull() {
				return nil
			}
			rt, e := cur.ReadRawText()
			refusalText = &rt
			return e
		case "content":
			hasContent = true
			if cur.TryConsumeNull() {
				return nil
			}
			b, ok := cur.Peek()
			if !ok {
				return NewInvalidRequestError("unexpected EOF in message content", "messages")
			}
			if b == '"' {
				rt, e := cur.ReadRawText()
				if e != nil {
					return e
				}
				contentBlocks = append(contentBlocks, ContentBlock{Type: ContentText, Text: rt})
				return nil
			}
			return cur.ReadArray(func(_ int) error {
				part, e := decodeChatContentPart(cur)
				if e != nil {
					return e
				}
				contentBlocks = append(contentBlocks, part)
				return nil
			})
		case "tool_calls":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadArray(func(_ int) error {
				tc, e := decodeChatMessageToolCall(cur)
				if e != nil {
					return e
				}
				toolCalls = append(toolCalls, tc)
				return nil
			})
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in message", "messages")
		}
	})
	if err != nil {
		return Message{}, err
	}
	if !sawRole {
		return Message{}, NewInvalidRequestError("message role is required", "messages")
	}

	switch roleStr {
	case "system":
		return NewMessage(RoleSystem, contentBlocks)
	case "developer":
		return NewMessage(RoleDeveloper, contentBlocks)
	case "user":
		return NewMessage(RoleUser, contentBlocks)
	case "assistant":
		blocks := make([]ContentBlock, 0, len(contentBlocks)+len(toolCalls)+1)
		blocks = append(blocks, contentBlocks...)
		if refusalText != nil {
			blocks = append(blocks, ContentBlock{Type: ContentRefusal, Text: *refusalText})
		}
		blocks = append(blocks, toolCalls...)
		if len(blocks) == 0 && hasContent {
			blocks = append(blocks, ContentBlock{Type: ContentText, Text: RawTextFromString("")})
		}
		return NewMessage(RoleAssistant, blocks)
	case "tool":
		if toolCallID == "" {
			return Message{}, NewInvalidRequestError("tool message requires tool_call_id", "tool_call_id")
		}
		return NewMessage(RoleTool, []ContentBlock{{
			Type:       ContentToolResult,
			ToolCallID: toolCallID,
			SubBlocks:  contentBlocks,
		}})
	default:
		return Message{}, NewInvalidRequestError("unsupported role "+roleStr, "messages")
	}
}

func decodeChatContentPart(cur *jsonx.Cursor) (ContentBlock, error) {
	var partType string
	var text RawText
	var media MediaSource
	var detail string

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := cur.ReadString()
			partType = v
			return e
		case "text":
			rt, e := cur.ReadRawText()
			text = rt
			return e
		case "refusal":
			rt, e := cur.ReadRawText()
			text = rt
			return e
		case "image_url":
			return cur.ReadObject(func(ik []byte) error {
				switch string(ik) {
				case "url":
					u, e := cur.ReadString()
					if e == nil {
						media = parseDataOrRemoteURL(u)
					}
					return e
				case "detail":
					d, e := cur.ReadString()
					detail = d
					return e
				default:
					return NewInvalidRequestError("unknown field "+string(ik)+" in image_url", "messages")
				}
			})
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in content part", "messages")
		}
	})
	if err != nil {
		return ContentBlock{}, err
	}

	switch partType {
	case "text":
		return ContentBlock{Type: ContentText, Text: text}, nil
	case "refusal":
		return ContentBlock{Type: ContentRefusal, Text: text}, nil
	case "image_url":
		return ContentBlock{Type: ContentImage, Media: media, Detail: detail}, nil
	case "file", "input_file":
		return ContentBlock{}, NewUnsupportedCapabilityError("file input is not supported in openai_chat")
	default:
		return ContentBlock{}, NewInvalidRequestError("unsupported content part type "+partType, "messages")
	}
}

func decodeChatMessageToolCall(cur *jsonx.Cursor) (ContentBlock, error) {
	var id, tcType, name string
	var argsRaw []byte

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "id":
			v, e := cur.ReadString()
			id = v
			return e
		case "type":
			v, e := cur.ReadString()
			tcType = v
			return e
		case "function":
			return cur.ReadObject(func(fk []byte) error {
				switch string(fk) {
				case "name":
					v, e := cur.ReadString()
					name = v
					return e
				case "arguments":
					s, e := cur.ReadString()
					if e != nil {
						return e
					}
					argsRaw = []byte(s)
					return nil
				default:
					return NewInvalidRequestError("unknown field "+string(fk)+" in tool_call.function", "messages")
				}
			})
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in tool_call", "messages")
		}
	})
	if err != nil {
		return ContentBlock{}, err
	}
	if tcType != "" && tcType != "function" {
		return ContentBlock{}, NewInvalidRequestError("unsupported tool_call type "+tcType, "messages")
	}
	if id == "" || name == "" {
		return ContentBlock{}, NewInvalidRequestError("tool_call requires id and function.name", "messages")
	}
	return ContentBlock{
		Type:       ContentToolCall,
		ToolCallID: id,
		ToolName:   name,
		Arguments:  argsRaw,
	}, nil
}

func decodeChatTool(cur *jsonx.Cursor) (Tool, error) {
	var tType string
	var out Tool
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := cur.ReadString()
			tType = v
			return e
		case "function":
			return cur.ReadObject(func(fk []byte) error {
				switch string(fk) {
				case "name":
					v, e := cur.ReadString()
					out.Name = v
					return e
				case "description":
					v, e := cur.ReadString()
					out.Description = v
					return e
				case "parameters":
					raw, e := cur.ReadRawValue()
					out.Parameters = raw
					return e
				case "strict":
					if cur.TryConsumeNull() {
						return nil
					}
					v, e := cur.ReadBool()
					out.Strict = &v
					return e
				default:
					return NewInvalidRequestError("unknown field "+string(fk)+" in tool.function", "tools")
				}
			})
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in tool", "tools")
		}
	})
	if err != nil {
		return Tool{}, err
	}
	if tType != "function" || out.Name == "" {
		return Tool{}, NewInvalidRequestError("openai_chat tools must specify type='function' and function.name", "tools")
	}
	out.Type = ToolFunction
	return out, nil
}

func decodeChatToolChoice(cur *jsonx.Cursor) (ToolChoice, error) {
	b, ok := cur.Peek()
	if !ok {
		return ToolChoice{}, NewInvalidRequestError("unexpected EOF in tool_choice", "tool_choice")
	}
	if b == '"' {
		s, err := cur.ReadString()
		if err != nil {
			return ToolChoice{}, err
		}
		switch s {
		case "none":
			return ToolChoice{Mode: ToolChoiceNone}, nil
		case "auto":
			return ToolChoice{Mode: ToolChoiceAuto}, nil
		case "required":
			return ToolChoice{Mode: ToolChoiceRequired}, nil
		default:
			return ToolChoice{}, NewInvalidRequestError("unsupported tool_choice "+s, "tool_choice")
		}
	}
	var tcType, fnName string
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := cur.ReadString()
			tcType = v
			return e
		case "function":
			return cur.ReadObject(func(fk []byte) error {
				switch string(fk) {
				case "name":
					v, e := cur.ReadString()
					fnName = v
					return e
				default:
					return NewInvalidRequestError("unknown field "+string(fk)+" in tool_choice.function", "tool_choice")
				}
			})
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in tool_choice", "tool_choice")
		}
	})
	if err != nil {
		return ToolChoice{}, err
	}
	if tcType != "function" || fnName == "" {
		return ToolChoice{}, NewInvalidRequestError("tool_choice object requires type='function' and function.name", "tool_choice")
	}
	return ToolChoice{Mode: ToolChoiceTool, Name: fnName}, nil
}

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
