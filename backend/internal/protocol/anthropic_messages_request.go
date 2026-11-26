package protocol

import (
	"strconv"
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func mapParseErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*Error); ok {
		return err
	}
	return NewInvalidRequestError(err.Error(), "")
}

func decodeAnthropicRequest(body []byte) (*Request, error) {
	cur := jsonx.NewCursor(body)
	req := &Request{}
	var seen uint32
	const (
		reqModel = 1 << 0
		reqMsgs  = 1 << 1
	)
	var systemMsgs []Message
	var convMsgs []Message

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "model":
			seen |= reqModel
			v, e := cur.ReadString()
			req.Model = v
			return e
		case "system":
			if cur.TryConsumeNull() {
				return nil
			}
			b, ok := cur.Peek()
			if !ok {
				return NewInvalidRequestError("unexpected EOF in system", "system")
			}
			if b == '"' {
				rt, e := cur.ReadRawText()
				if e == nil {
					systemMsgs = append(systemMsgs, Message{
						Role:    RoleSystem,
						Content: []ContentBlock{{Type: ContentText, Text: rt}},
					})
				}
				return e
			}
			var blocks []ContentBlock
			if e := cur.ReadArray(func(_ int) error {
				blk, be := decodeAnthropicBlock(&cur)
				if be == nil {
					blocks = append(blocks, blk)
				}
				return be
			}); e != nil {
				return e
			}
			systemMsgs = append(systemMsgs, Message{Role: RoleSystem, Content: blocks})
			return nil
		case "messages":
			seen |= reqMsgs
			return cur.ReadArray(func(_ int) error {
				m, e := decodeAnthropicMessage(&cur)
				if e == nil {
					convMsgs = append(convMsgs, m)
				}
				return e
			})
		case "max_tokens":
			v, e := cur.ReadInt()
			req.MaxTokens = &v
			return e
		case "stream":
			v, e := cur.ReadBool()
			req.Stream = v
			req.IncludeUsage = v
			return e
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
		case "stop_sequences":
			if cur.TryConsumeNull() {
				return nil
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
				t, e := decodeAnthropicTool(&cur)
				if e == nil {
					req.Tools = append(req.Tools, t)
				}
				return e
			})
		case "tool_choice":
			if cur.TryConsumeNull() {
				return nil
			}
			return decodeAnthropicToolChoice(&cur, req)
		case "thinking":
			if req.AnthropicOptions == nil {
				req.AnthropicOptions = &AnthropicRequestOptions{}
			}
			v, e := readRawJSONObject(&cur, "thinking")
			req.AnthropicOptions.Thinking = v
			return e
		case "cache_control":
			if req.AnthropicOptions == nil {
				req.AnthropicOptions = &AnthropicRequestOptions{}
			}
			v, e := readRawJSONObject(&cur, "cache_control")
			req.AnthropicOptions.CacheControl = v
			return e
		case "metadata":
			if req.AnthropicOptions == nil {
				req.AnthropicOptions = &AnthropicRequestOptions{}
			}
			v, e := readRawJSONObject(&cur, "metadata")
			req.AnthropicOptions.Metadata = v
			return e
		case "output_config":
			if req.AnthropicOptions == nil {
				req.AnthropicOptions = &AnthropicRequestOptions{}
			}
			v, e := readRawJSONObject(&cur, "output_config")
			req.AnthropicOptions.OutputConfig = v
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
		return nil, NewInvalidRequestError("model and messages are required", "messages")
	}
	req.Messages = append(systemMsgs, convMsgs...)
	return req, nil
}

func decodeAnthropicMessage(cur *jsonx.Cursor) (Message, error) {
	var roleStr string
	var blocks []ContentBlock
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "role":
			v, e := cur.ReadString()
			roleStr = v
			return e
		case "content":
			b, ok := cur.Peek()
			if !ok {
				return NewInvalidRequestError("unexpected EOF in message.content", "messages")
			}
			if b == '"' {
				rt, e := cur.ReadRawText()
				if e == nil {
					blocks = append(blocks, ContentBlock{Type: ContentText, Text: rt})
				}
				return e
			}
			return cur.ReadArray(func(_ int) error {
				blk, e := decodeAnthropicBlock(cur)
				if e == nil {
					blocks = append(blocks, blk)
				}
				return e
			})
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in message", "messages")
		}
	})
	if err != nil {
		return Message{}, err
	}
	var role Role
	switch roleStr {
	case "user":
		role = RoleUser
	case "assistant":
		role = RoleAssistant
	default:
		return Message{}, NewInvalidRequestError("unsupported anthropic message role "+roleStr, "messages")
	}
	return NewMessage(role, blocks)
}

func decodeAnthropicBlock(cur *jsonx.Cursor) (ContentBlock, error) {
	var bType, id, name, toolUseID, thinkingStr, sigStr, redactedData string
	var text RawText
	var inputRaw []byte
	var media MediaSource
	var cacheControl []byte
	var citations []byte
	var isError bool
	var hasRedactedData bool
	var idSeen, nameSeen, inputSeen, toolUseIDSeen, thinkingSeen, signatureSeen bool
	var resultSubBlocks []ContentBlock

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := cur.ReadString()
			bType = v
			return e
		case "text":
			rt, e := cur.ReadRawText()
			text = rt
			return e
		case "source":
			return cur.ReadObject(func(sk []byte) error {
				switch string(sk) {
				case "type":
					v, e := cur.ReadString()
					if e == nil {
						switch v {
						case "base64":
							media.Kind = MediaBase64
						case "url":
							media.Kind = MediaURL
						default:
							return NewInvalidRequestError("unsupported anthropic media source type "+v, "messages")
						}
					}
					return e
				case "media_type":
					v, e := cur.ReadString()
					media.MIMEType = v
					return e
				case "data":
					v, e := cur.ReadString()
					media.Data = v
					return e
				case "url":
					v, e := cur.ReadString()
					media.URL = v
					return e
				default:
					return NewInvalidRequestError("unknown field "+string(sk)+" in source", "messages")
				}
			})
		case "id":
			v, e := cur.ReadString()
			id = v
			idSeen = e == nil
			return e
		case "name":
			v, e := cur.ReadString()
			name = v
			nameSeen = e == nil
			return e
		case "input":
			raw, e := cur.ReadRawValue()
			if e != nil {
				return e
			}
			obj, objErr := parseJSONObjectBytes(raw)
			inputRaw = obj
			inputSeen = objErr == nil
			return objErr
		case "tool_use_id":
			v, e := cur.ReadString()
			toolUseID = v
			toolUseIDSeen = e == nil
			return e
		case "is_error":
			v, e := cur.ReadBool()
			isError = v
			return e
		case "content":
			b, ok := cur.Peek()
			if !ok {
				return NewInvalidRequestError("unexpected EOF in tool_result content", "messages")
			}
			if b == '"' {
				rt, e := cur.ReadRawText()
				if e == nil {
					resultSubBlocks = append(resultSubBlocks, ContentBlock{Type: ContentText, Text: rt})
				}
				return e
			}
			return cur.ReadArray(func(_ int) error {
				sub, e := decodeAnthropicBlock(cur)
				if e == nil {
					resultSubBlocks = append(resultSubBlocks, sub)
				}
				return e
			})
		case "thinking":
			v, e := cur.ReadString()
			thinkingStr = v
			thinkingSeen = e == nil
			return e
		case "signature":
			v, e := cur.ReadString()
			sigStr = v
			signatureSeen = e == nil
			return e
		case "data":
			v, e := cur.ReadString()
			redactedData = v
			hasRedactedData = e == nil
			return e
		case "cache_control":
			var e error
			cacheControl, e = readAnthropicRawOption(cur, "cache_control")
			return e
		case "citations":
			raw, e := cur.ReadRawValue()
			if e != nil {
				return e
			}
			citationCursor := jsonx.NewCursor(raw)
			first, ok := citationCursor.Peek()
			if !ok || first != '[' {
				return NewInvalidRequestError("citations must be an array", "citations")
			}
			citations = raw
			return nil
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in anthropic block", "messages")
		}
	})
	if err != nil {
		return ContentBlock{}, err
	}
	if citations != nil && bType != "text" {
		return ContentBlock{}, NewInvalidRequestError("citations are only supported on text blocks", "citations")
	}

	switch bType {
	case "text":
		return ContentBlock{Type: ContentText, Text: text, AnthropicCacheControl: cacheControl, AnthropicCitations: citations}, nil
	case "image":
		return ContentBlock{Type: ContentImage, Media: media, AnthropicCacheControl: cacheControl}, nil
	case "document":
		return ContentBlock{Type: ContentFile, Media: media, AnthropicCacheControl: cacheControl}, nil
	case "tool_use":
		if !idSeen || id == "" || !nameSeen || name == "" || !inputSeen {
			return ContentBlock{}, NewInvalidRequestError("tool_use requires non-empty id, name, and input", "messages")
		}
		return ContentBlock{
			Type:                  ContentToolCall,
			ToolCallID:            id,
			ToolName:              name,
			Arguments:             inputRaw,
			AnthropicCacheControl: cacheControl,
		}, nil
	case "tool_result":
		if !toolUseIDSeen || toolUseID == "" {
			return ContentBlock{}, NewInvalidRequestError("tool_result requires non-empty tool_use_id", "messages")
		}
		return ContentBlock{
			Type:                  ContentToolResult,
			ToolCallID:            toolUseID,
			SubBlocks:             resultSubBlocks,
			IsError:               isError,
			AnthropicCacheControl: cacheControl,
		}, nil
	case "thinking":
		if !thinkingSeen || !signatureSeen || sigStr == "" {
			return ContentBlock{}, NewInvalidRequestError("thinking requires thinking text and a non-empty signature", "messages")
		}
		return ContentBlock{
			Type:                  ContentThinking,
			Thinking:              thinkingStr,
			AnthropicCacheControl: cacheControl,
			Replay: ThinkingReplay{
				Source:    ThinkingSourceAnthropic,
				Signature: sigStr,
			},
		}, nil
	case "redacted_thinking":
		if !hasRedactedData {
			return ContentBlock{}, NewInvalidRequestError("redacted_thinking requires data", "messages")
		}
		return ContentBlock{Type: ContentThinking, AnthropicCacheControl: cacheControl, Replay: ThinkingReplay{
			Source: ThinkingSourceAnthropic, Redacted: true, RedactedData: redactedData,
		}}, nil
	default:
		return ContentBlock{}, NewInvalidRequestError("unsupported anthropic content block type "+bType, "messages")
	}
}

func decodeAnthropicTool(cur *jsonx.Cursor) (Tool, error) {
	raw, err := cur.ReadRawValue()
	if err != nil {
		return Tool{}, err
	}
	sub := jsonx.NewCursor(raw)
	var tType string
	var out Tool
	out.RawConfig = raw

	if err := sub.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := sub.ReadString()
			tType = v
			return e
		case "name":
			v, e := sub.ReadString()
			out.Name = v
			return e
		case "description":
			v, e := sub.ReadString()
			out.Description = v
			return e
		case "input_schema":
			rawSchema, e := sub.ReadRawValue()
			out.Parameters = rawSchema
			return e
		case "strict":
			v, e := sub.ReadBool()
			out.Strict = &v
			return e
		case "cache_control", "input_examples", "eager_input_streaming":
			if out.AnthropicOptions == nil {
				out.AnthropicOptions = &AnthropicToolOptions{}
			}
			raw, e := readAnthropicRawOption(&sub, string(key))
			if e != nil {
				return e
			}
			switch string(key) {
			case "cache_control":
				out.AnthropicOptions.CacheControl = raw
			case "input_examples":
				out.AnthropicOptions.InputExamples = raw
			case "eager_input_streaming":
				out.AnthropicOptions.EagerInputStreaming = raw
			}
			return nil
		case "defer_loading", "allowed_callers":
			return NewUnsupportedCapabilityError("Anthropic tool search and hosted tool caller options are outside the conversion scope")
		default:
			if tType == "" || tType == "custom" {
				return NewInvalidRequestError("unknown field "+string(key)+" in anthropic tool", "tools")
			}
			return sub.SkipValue()
		}
	}); err != nil {
		return Tool{}, err
	}

	switch {
	case tType == "" || tType == "custom":
		if out.Name == "" {
			return Tool{}, NewInvalidRequestError("anthropic tool requires name", "tools")
		}
		out.Type = ToolFunction
	case strings.HasPrefix(tType, "web_search"):
		out.Type = ToolWebSearch
	case strings.HasPrefix(tType, "computer"):
		out.Type = ToolComputerUse
	case strings.HasPrefix(tType, "bash"), strings.HasPrefix(tType, "code_execution"):
		out.Type = ToolCodeInterpreter
	default:
		return Tool{}, NewInvalidRequestError("unsupported anthropic tool type "+tType, "tools")
	}
	return out, nil
}

func readAnthropicRawOption(cur *jsonx.Cursor, field string) ([]byte, error) {
	if cur.TryConsumeNull() {
		return nil, nil
	}
	raw, err := cur.ReadRawValue()
	if err != nil {
		return nil, err
	}
	first := raw[0]
	switch field {
	case "cache_control":
		if first != '{' {
			return nil, NewInvalidRequestError("expected object", field)
		}
	case "input_examples":
		if first != '[' {
			return nil, NewInvalidRequestError("expected array", field)
		}
		array := jsonx.NewCursor(raw)
		if err := array.ReadArray(func(_ int) error {
			if err := array.ReadObject(func(_ []byte) error { return array.SkipValue() }); err != nil {
				return NewInvalidRequestError("input_examples entries must be objects", field)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	case "eager_input_streaming":
		if first != 't' && first != 'f' {
			return nil, NewInvalidRequestError("expected boolean", field)
		}
		boolean := jsonx.NewCursor(raw)
		if _, err := boolean.ReadBool(); err != nil {
			return nil, NewInvalidRequestError("expected boolean", field)
		}
	}
	return raw, nil
}

func decodeAnthropicToolChoice(cur *jsonx.Cursor, req *Request) error {
	var tcType, tcName string
	var disableParallel *bool
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := cur.ReadString()
			tcType = v
			return e
		case "name":
			v, e := cur.ReadString()
			tcName = v
			return e
		case "disable_parallel_tool_use":
			v, e := cur.ReadBool()
			disableParallel = &v
			return e
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in tool_choice", "tool_choice")
		}
	})
	if err != nil {
		return err
	}
	switch tcType {
	case "auto":
		req.ToolChoice = ToolChoice{Mode: ToolChoiceAuto}
	case "none":
		req.ToolChoice = ToolChoice{Mode: ToolChoiceNone}
	case "any":
		req.ToolChoice = ToolChoice{Mode: ToolChoiceRequired}
	case "tool":
		if tcName == "" {
			return NewInvalidRequestError("tool_choice type='tool' requires name", "tool_choice")
		}
		req.ToolChoice = ToolChoice{Mode: ToolChoiceTool, Name: tcName}
	default:
		return NewInvalidRequestError("unsupported anthropic tool_choice type "+tcType, "tool_choice")
	}
	if disableParallel != nil && req.ParallelToolCalls == nil {
		allowed := !*disableParallel
		req.ParallelToolCalls = &allowed
	}
	return nil
}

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
