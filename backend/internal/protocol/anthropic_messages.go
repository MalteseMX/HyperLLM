package protocol

import (
	"fmt"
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

func decodeAnthropicResponse(body []byte) (*Response, error) {
	cur := jsonx.NewCursor(body)
	resp := &Response{
		Message:      Message{Role: RoleAssistant},
		FinishReason: FinishStop,
	}
	var stopReason string
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "id":
			v, e := cur.ReadString()
			resp.ID = v
			return e
		case "model":
			v, e := cur.ReadString()
			resp.Model = v
			return e
		case "content":
			return cur.ReadArray(func(_ int) error {
				blk, e := decodeAnthropicBlock(&cur)
				if e == nil {
					resp.Message.Content = append(resp.Message.Content, blk)
				}
				return e
			})
		case "stop_reason":
			if cur.TryConsumeNull() {
				return nil
			}
			sr, e := cur.ReadString()
			stopReason = sr
			return e
		case "stop_sequence":
			if cur.TryConsumeNull() {
				return nil
			}
			sequence, e := cur.ReadString()
			if e == nil {
				resp.AnthropicStopSequence = &sequence
			}
			return e
		case "stop_details":
			details, e := readAnthropicStopDetails(&cur)
			resp.AnthropicStopDetails = details
			return e
		case "usage":
			if cur.TryConsumeNull() {
				return nil
			}
			u, e := decodeAnthropicUsage(&cur)
			if e == nil {
				resp.Usage = &u
			}
			return e
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return nil, NewProtocolViolationError(fmt.Sprintf("decode anthropic response: %v", err))
	}
	resp.AnthropicStopReason = stopReason
	if stopReason == "" {
		return nil, NewProtocolViolationError("anthropic response is missing stop_reason")
	}
	resp.FinishReason = mapAnthropicStopReason(stopReason)
	if (stopReason == "stop_sequence") != (resp.AnthropicStopSequence != nil) {
		return nil, NewProtocolViolationError("anthropic stop_sequence does not match stop_reason")
	}
	return resp, nil
}

func readAnthropicStopDetails(cur *jsonx.Cursor) ([]byte, error) {
	raw, err := cur.ReadRawValue()
	if err != nil {
		return nil, err
	}
	value := jsonx.NewCursor(raw)
	if value.TryConsumeNull() {
		if err := value.ExpectEOF(); err != nil {
			return nil, err
		}
		return raw, nil
	}
	if _, err := parseJSONObjectBytes(raw); err != nil {
		return nil, NewInvalidRequestError("stop_details must be an object or null", "stop_details")
	}
	return raw, nil
}

func validateAnthropicStopDetails(raw []byte) error {
	if raw == nil {
		return nil
	}
	cur := jsonx.NewCursor(raw)
	if cur.TryConsumeNull() {
		if err := cur.ExpectEOF(); err != nil {
			return NewInvalidRequestError("invalid stop_details JSON", "stop_details")
		}
		return nil
	}
	if _, err := parseJSONObjectBytes(raw); err != nil {
		return NewInvalidRequestError("stop_details must be an object or null", "stop_details")
	}
	return nil
}

func decodeAnthropicUsage(cur *jsonx.Cursor) (Usage, error) {
	var u Usage
	var cacheWriteSeen bool
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "input_tokens":
			v, e := readUsageTokenCount(cur, "usage.input_tokens")
			u.InputTokens = v
			return e
		case "output_tokens":
			v, e := readUsageTokenCount(cur, "usage.output_tokens")
			u.OutputTokens = v
			return e
		case "cache_read_input_tokens":
			v, e := readUsageTokenCount(cur, "usage.cache_read_input_tokens")
			u.CacheReadTokens = v
			return e
		case "cache_creation_input_tokens":
			v, e := readUsageTokenCount(cur, "usage.cache_creation_input_tokens")
			u.CacheWriteTokens = v
			cacheWriteSeen = e == nil
			return e
		case "cache_creation":
			var e error
			u.CacheWriteBreakdown, e = decodeCacheWriteBreakdown(
				cur, ProtocolAnthropicMessages, "ephemeral_5m_input_tokens", "ephemeral_1h_input_tokens",
			)
			return e
		case "output_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(detailKey []byte) error {
				if string(detailKey) == "thinking_tokens" {
					v, e := readUsageTokenCount(cur, "usage.output_tokens_details.thinking_tokens")
					u.ReasoningTokens = v
					return e
				}
				return cur.SkipValue()
			})
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return Usage{}, err
	}
	if u.CacheWriteBreakdown != nil {
		breakdownTotal, err := cacheWriteBreakdownTotal(u.CacheWriteBreakdown)
		if err != nil {
			return Usage{}, err
		}
		if cacheWriteSeen && u.CacheWriteTokens != breakdownTotal {
			return Usage{}, NewProtocolViolationError("Anthropic cache_creation_input_tokens does not match cache_creation details")
		}
		u.CacheWriteTokens = breakdownTotal
	}
	if u.ReasoningTokens > u.OutputTokens {
		return Usage{}, NewProtocolViolationError("Anthropic thinking_tokens exceed output_tokens")
	}
	return u, nil
}

func encodeAnthropicResponse(resp *Response, dst []byte) ([]byte, error) {
	if resp.Message.OpenAIResponsesPhase != "" {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in anthropic_messages")
	}
	if err := validateCacheWriteBreakdown(ProtocolAnthropicMessages, resp.Usage); err != nil {
		return nil, err
	}
	if hasOpenAIResponsesAnnotations(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in anthropic_messages")
	}
	dst = append(dst, `{"id":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.ID)
	dst = append(dst, `,"type":"message","role":"assistant","model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.Model)
	dst = append(dst, `,"content":[`...)
	for i, b := range resp.Message.Content {
		if i > 0 {
			dst = append(dst, ',')
		}
		if b.Type == ContentRefusal {
			dst = append(dst, `{"type":"text","text":`...)
			dst = b.Text.WriteJSONString(dst)
			dst = append(dst, '}')
			continue
		}
		var err error
		dst, err = encodeAnthropicBlock(dst, b)
		if err != nil {
			return nil, err
		}
	}
	dst = append(dst, `],"stop_reason":`...)
	stopReason := resp.AnthropicStopReason
	if stopReason == "" {
		stopReason = mapFinishReasonToAnthropic(resp.FinishReason)
	}
	dst = jsonx.AppendEscapedJSONString(dst, stopReason)
	dst = append(dst, `,"stop_sequence":`...)
	if resp.AnthropicStopSequence == nil {
		dst = append(dst, "null"...)
	} else {
		dst = jsonx.AppendEscapedJSONString(dst, *resp.AnthropicStopSequence)
	}
	if resp.AnthropicStopDetails == nil {
		dst = append(dst, `,"stop_details":null`...)
	} else {
		if err := validateAnthropicStopDetails(resp.AnthropicStopDetails); err != nil {
			return nil, err
		}
		comma := true
		var detailsErr error
		dst, detailsErr = appendRawJSONField(dst, &comma, "stop_details", resp.AnthropicStopDetails)
		if detailsErr != nil {
			return nil, detailsErr
		}
	}
	if resp.Usage != nil {
		dst = append(dst, `,"usage":`...)
		dst = appendAnthropicUsage(dst, *resp.Usage)
	}
	dst = append(dst, '}')
	return dst, nil
}

func appendAnthropicUsage(dst []byte, u Usage) []byte {
	dst = append(dst, `{"input_tokens":`...)
	dst = strconv.AppendUint(dst, u.InputTokens, 10)
	dst = append(dst, `,"cache_creation_input_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheWriteTokens, 10)
	dst = append(dst, `,"cache_read_input_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheReadTokens, 10)
	dst = append(dst, `,"output_tokens":`...)
	dst = strconv.AppendUint(dst, u.OutputTokens, 10)
	if details := u.CacheWriteBreakdown; details != nil && details.Protocol == ProtocolAnthropicMessages {
		dst = append(dst, `,"cache_creation":{"ephemeral_5m_input_tokens":`...)
		dst = strconv.AppendUint(dst, details.ShortTTLTokens, 10)
		dst = append(dst, `,"ephemeral_1h_input_tokens":`...)
		dst = strconv.AppendUint(dst, details.LongTTLTokens, 10)
		dst = append(dst, '}')
	}
	if u.ReasoningTokens > 0 {
		dst = append(dst, `,"output_tokens_details":{"thinking_tokens":`...)
		dst = strconv.AppendUint(dst, u.ReasoningTokens, 10)
		dst = append(dst, '}')
	}
	dst = append(dst, '}')
	return dst
}

func mapAnthropicStopReason(sr string) FinishReason {
	switch sr {
	case "max_tokens":
		return FinishLength
	case "model_context_window_exceeded", "server_timeout":
		return FinishLength
	case "tool_use":
		return FinishToolCalls
	case "refusal":
		return FinishContentFilter
	case "end_turn", "stop_sequence":
		return FinishStop
	default:
		return FinishError
	}
}

func mapFinishReasonToAnthropic(fr FinishReason) string {
	switch fr {
	case FinishLength:
		return "max_tokens"
	case FinishToolCalls:
		return "tool_use"
	case FinishContentFilter:
		return "refusal"
	default:
		return "end_turn"
	}
}

// --- Streaming Reader & Writer for anthropic_messages ---

type anthropicStreamReader struct {
	sse                 *SseDecoder
	blockStates         map[int]anthropicStreamBlockState
	nextBlockIndex      int
	messageStarted      bool
	messageDeltaSeen    bool
	pendingUsage        *Usage
	pendingFinish       FinishReason
	pendingStopReason   string
	pendingStopSequence *string
	pendingStopDetails  []byte
	emittedDone         bool
}

type anthropicStreamBlockState struct {
	contentType        ContentType
	isRedactedThinking bool
}

func newAnthropicStreamReader() *anthropicStreamReader {
	return &anthropicStreamReader{
		sse:           NewSseDecoder(),
		blockStates:   make(map[int]anthropicStreamBlockState),
		pendingFinish: FinishStop,
	}
}

func (r *anthropicStreamReader) requireActiveBlock(index int, contentType ContentType) error {
	block, ok := r.blockStates[index]
	if !ok {
		return NewProtocolViolationError("anthropic content delta references an unknown block")
	}
	if block.contentType != contentType || block.isRedactedThinking {
		return NewProtocolViolationError("anthropic content delta does not match its block type")
	}
	return nil
}

func (r *anthropicStreamReader) Feed(chunk []byte, emit func(StreamEvent) error) error {
	return r.sse.Feed(chunk, func(event, data []byte) error {
		return r.handleEvent(string(event), data, emit)
	})
}

func (r *anthropicStreamReader) Finish(emit func(StreamEvent) error) error {
	if err := r.sse.Finish(); err != nil {
		return err
	}
	if !r.emittedDone {
		return NewProtocolViolationError("anthropic SSE stream ended without message_stop or error")
	}
	return nil
}

func (r *anthropicStreamReader) flushStop(emit func(StreamEvent) error) error {
	if r.emittedDone {
		return nil
	}
	r.emittedDone = true
	if r.pendingUsage != nil {
		if err := emit(StreamEvent{Kind: EventUsage, Usage: r.pendingUsage}); err != nil {
			return err
		}
		r.pendingUsage = nil
	}
	openToolCallBlock := false
	for _, block := range r.blockStates {
		openToolCallBlock = block.contentType == ContentToolCall
	}
	return emit(StreamEvent{
		Kind:                  EventResponseCompleted,
		FinishReason:          r.pendingFinish,
		AnthropicStopReason:   r.pendingStopReason,
		AnthropicStopSequence: r.pendingStopSequence,
		AnthropicStopDetails:  r.pendingStopDetails,
		OpenToolCallBlock:     openToolCallBlock,
	})
}

func (r *anthropicStreamReader) handleEvent(eventName string, data []byte, emit func(StreamEvent) error) error {
	if r.emittedDone {
		return NewProtocolViolationError("anthropic emitted an event after termination")
	}
	cur := jsonx.NewCursor(data)
	switch eventName {
	case "message_start":
		if r.messageStarted {
			return NewProtocolViolationError("anthropic emitted more than one message_start")
		}
		var id, model string
		var initUsage *Usage
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "message" {
				return cur.ReadObject(func(mk []byte) error {
					switch string(mk) {
					case "id":
						v, e := cur.ReadString()
						id = v
						return e
					case "model":
						v, e := cur.ReadString()
						model = v
						return e
					case "usage":
						if cur.TryConsumeNull() {
							return nil
						}
						u, e := decodeAnthropicUsage(&cur)
						if e == nil {
							initUsage = &u
						}
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic message_start: %v", err))
		}
		if initUsage != nil {
			r.pendingUsage = initUsage
		}
		r.messageStarted = true
		return emit(StreamEvent{Kind: EventMessageStart, ResponseID: id, Model: model})

	case "content_block_start":
		if !r.messageStarted || r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic content_block_start is outside the content phase")
		}
		if len(r.blockStates) != 0 {
			return NewProtocolViolationError("anthropic started a content block before stopping the previous block")
		}
		var idx int
		var indexSeen bool
		var blk ContentBlock
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "index":
				v, e := cur.ReadInt()
				idx = v
				indexSeen = e == nil
				return e
			case "content_block":
				b, e := decodeAnthropicBlock(&cur)
				blk = b
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic content_block_start: %v", err))
		}
		if !indexSeen || idx != r.nextBlockIndex {
			return NewProtocolViolationError("anthropic content block index is missing or out of order")
		}
		r.nextBlockIndex++
		r.blockStates[idx] = anthropicStreamBlockState{
			contentType:        blk.Type,
			isRedactedThinking: blk.Type == ContentThinking && blk.Replay.Redacted,
		}
		return emit(StreamEvent{
			Kind:       EventContentBlockStart,
			BlockIndex: idx,
			BlockType:  blk.Type,
			ToolCallID: blk.ToolCallID,
			ToolName:   blk.ToolName,
			Replay:     blk.Replay,
		})

	case "content_block_delta":
		if !r.messageStarted || r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic content_block_delta is outside the content phase")
		}
		var idx int
		var indexSeen bool
		var deltaType, text, thinking, sig, partialJSON string
		var citation []byte
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "index":
				v, e := cur.ReadInt()
				idx = v
				indexSeen = e == nil
				return e
			case "delta":
				return cur.ReadObject(func(dk []byte) error {
					switch string(dk) {
					case "type":
						v, e := cur.ReadString()
						deltaType = v
						return e
					case "text":
						v, e := cur.ReadString()
						text = v
						return e
					case "thinking":
						v, e := cur.ReadString()
						thinking = v
						return e
					case "signature":
						v, e := cur.ReadString()
						sig = v
						return e
					case "partial_json":
						v, e := cur.ReadString()
						partialJSON = v
						return e
					case "citation":
						raw, e := cur.ReadRawValue()
						if e != nil {
							return e
						}
						citation, e = parseJSONObjectBytes(raw)
						return e
					default:
						return cur.SkipValue()
					}
				})
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic content_block_delta: %v", err))
		}
		if !indexSeen {
			return NewProtocolViolationError("anthropic content_block_delta is missing its block index")
		}
		switch deltaType {
		case "text_delta":
			if err := r.requireActiveBlock(idx, ContentText); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: idx, BlockType: ContentText, TextDelta: text})
		case "thinking_delta":
			if err := r.requireActiveBlock(idx, ContentThinking); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: idx, BlockType: ContentThinking, Thinking: thinking})
		case "signature_delta":
			if err := r.requireActiveBlock(idx, ContentThinking); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventThinkingSignatureDelta, BlockIndex: idx, BlockType: ContentThinking, Signature: sig})
		case "input_json_delta":
			if err := r.requireActiveBlock(idx, ContentToolCall); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventToolInputDelta, BlockIndex: idx, ToolArgsJSON: partialJSON})
		case "citations_delta":
			if err := r.requireActiveBlock(idx, ContentText); err != nil {
				return err
			}
			if citation == nil {
				return NewProtocolViolationError("anthropic citations_delta is missing citation")
			}
			return emit(StreamEvent{Kind: EventCitationsDelta, BlockIndex: idx, BlockType: ContentText, Citation: citation})
		default:
			return NewProtocolViolationError("anthropic content_block_delta has an unknown delta type")
		}

	case "content_block_stop":
		if !r.messageStarted || r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic content_block_stop is outside the content phase")
		}
		var idx int
		var indexSeen bool
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "index" {
				v, e := cur.ReadInt()
				idx = v
				indexSeen = e == nil
				return e
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic content_block_stop: %v", err))
		}
		if !indexSeen {
			return NewProtocolViolationError("anthropic content_block_stop is missing its block index")
		}
		block, ok := r.blockStates[idx]
		if !ok {
			return NewProtocolViolationError("anthropic content_block_stop references an unknown block")
		}
		delete(r.blockStates, idx)
		return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: idx, BlockType: block.contentType})

	case "message_delta":
		if !r.messageStarted {
			return NewProtocolViolationError("anthropic message_delta arrived before message_start")
		}
		for _, block := range r.blockStates {
			if block.contentType != ContentToolCall {
				return NewProtocolViolationError("anthropic message_delta arrived before the content block stopped")
			}
		}
		var stopReason string
		var stopSequence *string
		var stopDetails []byte
		var deltaUsage *Usage
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "delta":
				return cur.ReadObject(func(dk []byte) error {
					switch string(dk) {
					case "stop_reason":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						stopReason = v
						return e
					case "stop_sequence":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						if e == nil {
							stopSequence = &v
						}
						return e
					case "stop_details":
						details, e := readAnthropicStopDetails(&cur)
						stopDetails = details
						return e
					default:
						return cur.SkipValue()
					}
				})
			case "stop_details":
				details, e := readAnthropicStopDetails(&cur)
				stopDetails = details
				return e
			case "usage":
				if cur.TryConsumeNull() {
					return nil
				}
				u, e := decodeAnthropicUsage(&cur)
				if e == nil {
					deltaUsage = &u
				}
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic message_delta: %v", err))
		}
		if stopReason == "" {
			return NewProtocolViolationError("anthropic message_delta is missing stop_reason")
		}
		if (stopReason == "stop_sequence") != (stopSequence != nil) {
			return NewProtocolViolationError("anthropic stop_sequence does not match stop_reason")
		}
		r.messageDeltaSeen = true
		r.pendingFinish = mapAnthropicStopReason(stopReason)
		r.pendingStopReason = stopReason
		r.pendingStopSequence = stopSequence
		r.pendingStopDetails = stopDetails
		if deltaUsage != nil {
			if r.pendingUsage == nil {
				r.pendingUsage = deltaUsage
			} else {
				if deltaUsage.InputTokens > 0 {
					r.pendingUsage.InputTokens = deltaUsage.InputTokens
				}
				if deltaUsage.CacheReadTokens > 0 {
					r.pendingUsage.CacheReadTokens = deltaUsage.CacheReadTokens
				}
				if deltaUsage.CacheWriteTokens > 0 {
					r.pendingUsage.CacheWriteTokens = deltaUsage.CacheWriteTokens
				}
				if deltaUsage.OutputTokens > 0 {
					r.pendingUsage.OutputTokens = deltaUsage.OutputTokens
				}
				if deltaUsage.ReasoningTokens > 0 {
					r.pendingUsage.ReasoningTokens = deltaUsage.ReasoningTokens
				}
				if deltaUsage.CacheWriteBreakdown != nil {
					breakdown := *deltaUsage.CacheWriteBreakdown
					r.pendingUsage.CacheWriteBreakdown = &breakdown
				}
			}
		}
		return nil

	case "message_stop":
		if !r.messageStarted || !r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic message_stop arrived before the final message_delta")
		}
		return r.flushStop(emit)

	case "error":
		r.emittedDone = true
		ev := decodeAnthropicError(502, data)
		return emit(StreamEvent{Kind: EventError, Error: &ev})
	}
	return nil
}

type anthropicStreamWriter struct {
	ctx        StreamWriteContext
	respID     string
	started    bool
	openBlocks map[int]ContentType
	lastUsage  *Usage
	terminated bool
}

func newAnthropicStreamWriter(ctx StreamWriteContext) *anthropicStreamWriter {
	return &anthropicStreamWriter{
		ctx:        ctx,
		openBlocks: make(map[int]ContentType),
	}
}

func (w *anthropicStreamWriter) WriteEvent(ev StreamEvent, dst []byte) ([]byte, error) {
	if ev.OpenAIResponsesPhase != "" {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in anthropic_messages")
	}
	if err := validateStreamCompletion(ProtocolAnthropicMessages, ev); err != nil {
		return nil, err
	}
	if err := validateCacheWriteBreakdown(ProtocolAnthropicMessages, ev.Usage); err != nil {
		return nil, err
	}
	if ev.ResponseID != "" && w.respID == "" {
		w.respID = ev.ResponseID
	}
	switch ev.Kind {
	case EventResponseStart, EventMessageStart:
		if !w.started {
			w.started = true
			id := w.respID
			if id == "" {
				id = "msg_hyperllm"
			}
			p := fmt.Sprintf(`{"type":"message_start","message":{"id":%s,"type":"message","role":"assistant","model":%s,"content":[],"stop_reason":null,"usage":{"input_tokens":0,"output_tokens":0}}}`,
				string(jsonx.AppendEscapedJSONString(nil, id)),
				string(jsonx.AppendEscapedJSONString(nil, w.ctx.Model)))
			dst = AppendSSENamedFrame(dst, "message_start", []byte(p))
		}
	case EventContentBlockStart:
		if ev.BlockType == ContentThinking && ev.Replay.Source == ThinkingSourceOpenAIResponses {
			return nil, NewUnsupportedCapabilityError("OpenAI Responses reasoning replay cannot be represented in anthropic_messages")
		}
		w.openBlocks[ev.BlockIndex] = ev.BlockType
		var blkJSON string
		switch ev.BlockType {
		case ContentToolCall:
			blkJSON = fmt.Sprintf(`{"type":"tool_use","id":%s,"name":%s,"input":{}}`,
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolCallID)),
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolName)))
		case ContentThinking:
			if ev.Replay.Redacted {
				blkJSON = `{"type":"redacted_thinking","data":` + string(jsonx.AppendEscapedJSONString(nil, ev.Replay.RedactedData)) + `}`
			} else {
				blkJSON = `{"type":"thinking","thinking":"","signature":""}`
			}
		default:
			blkJSON = `{"type":"text","text":""}`
		}
		p := fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":%s}`, ev.BlockIndex, blkJSON)
		dst = AppendSSENamedFrame(dst, "content_block_start", []byte(p))

	case EventContentBlockDelta:
		if _, open := w.openBlocks[ev.BlockIndex]; !open {
			blockType := ContentText
			initBlk := `{"type":"text","text":""}`
			if ev.BlockType == ContentThinking {
				blockType = ContentThinking
				initBlk = `{"type":"thinking","thinking":"","signature":""}`
			}
			w.openBlocks[ev.BlockIndex] = blockType
			dst = AppendSSENamedFrame(dst, "content_block_start",
				fmt.Appendf(nil, `{"type":"content_block_start","index":%d,"content_block":%s}`, ev.BlockIndex, initBlk))
		}
		if ev.BlockType == ContentThinking {
			txt := ev.Thinking
			if txt == "" {
				txt = ev.TextDelta
			}
			p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"thinking_delta","thinking":%s}}`,
				ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, txt)))
			dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))
		} else {
			p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"text_delta","text":%s}}`,
				ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, ev.TextDelta)))
			dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))
		}

	case EventCitationsDelta:
		citation, err := parseJSONObjectBytes(ev.Citation)
		if err != nil {
			return nil, err
		}
		if _, open := w.openBlocks[ev.BlockIndex]; !open {
			w.openBlocks[ev.BlockIndex] = ContentText
			dst = AppendSSENamedFrame(dst, "content_block_start",
				fmt.Appendf(nil, `{"type":"content_block_start","index":%d,"content_block":{"type":"text","text":""}}`, ev.BlockIndex))
		}
		p := fmt.Appendf(nil, `{"type":"content_block_delta","index":%d,"delta":{"type":"citations_delta","citation":%s}}`, ev.BlockIndex, citation)
		dst = AppendSSENamedFrame(dst, "content_block_delta", p)

	case EventResponsesAnnotation:
		return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in anthropic_messages")

	case EventThinkingSignatureDelta:
		p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"signature_delta","signature":%s}}`,
			ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, ev.Signature)))
		dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))

	case EventToolInputDelta:
		p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":%s}}`,
			ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, ev.ToolArgsJSON)))
		dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))

	case EventContentBlockStop:
		if _, open := w.openBlocks[ev.BlockIndex]; open {
			delete(w.openBlocks, ev.BlockIndex)
			p := fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, ev.BlockIndex)
			dst = AppendSSENamedFrame(dst, "content_block_stop", []byte(p))
		}

	case EventUsage:
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}

	case EventResponseCompleted:
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}
		if !w.terminated {
			w.terminated = true
			for idx, blockType := range w.openBlocks {
				if ev.OpenToolCallBlock && blockType == ContentToolCall {
					continue
				}
				dst = AppendSSENamedFrame(dst, "content_block_stop", fmt.Appendf(nil, `{"type":"content_block_stop","index":%d}`, idx))
			}
			clear(w.openBlocks)
			var usageField string
			if w.lastUsage != nil {
				usageField = string(appendAnthropicUsage(nil, *w.lastUsage))
			} else {
				usageField = `{"input_tokens":0,"output_tokens":0}`
			}
			stopReason := ev.AnthropicStopReason
			if stopReason == "" {
				stopReason = mapFinishReasonToAnthropic(ev.FinishReason)
			}
			stopSequence := "null"
			if ev.AnthropicStopSequence != nil {
				stopSequence = string(jsonx.AppendEscapedJSONString(nil, *ev.AnthropicStopSequence))
			}
			if err := validateAnthropicStopDetails(ev.AnthropicStopDetails); err != nil {
				return nil, err
			}
			p := fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%s,"stop_sequence":%s`,
				string(jsonx.AppendEscapedJSONString(nil, stopReason)), stopSequence)
			if ev.AnthropicStopDetails != nil {
				p += `,"stop_details":` + string(ev.AnthropicStopDetails)
			}
			p += `},"usage":` + usageField + `}`
			dst = AppendSSENamedFrame(dst, "message_delta", []byte(p))
			dst = AppendSSENamedFrame(dst, "message_stop", []byte(`{"type":"message_stop"}`))
		}

	case EventError:
		if !w.terminated {
			w.terminated = true
			if ev.Error != nil {
				_, errJSON, encodeErr := EncodeError(ProtocolAnthropicMessages, *ev.Error, nil)
				if encodeErr != nil {
					return nil, encodeErr
				}
				dst = AppendSSENamedFrame(dst, "error", errJSON)
			}
		}
	}
	return dst, nil
}
