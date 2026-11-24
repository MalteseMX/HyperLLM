package protocol

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func decodeOpenAIResponsesRequest(body []byte) (*Request, error) {
	cur := jsonx.NewCursor(body)
	req := &Request{}
	var seen uint32
	const (
		reqModel = 1 << 0
		reqInput = 1 << 1
	)

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "model":
			seen |= reqModel
			v, e := cur.ReadString()
			req.Model = v
			return e
		case "input":
			seen |= reqInput
			b, ok := cur.Peek()
			if !ok {
				return NewInvalidRequestError("unexpected EOF in input", "input")
			}
			if b == '"' {
				rt, e := cur.ReadRawText()
				if e != nil {
					return e
				}
				m, mErr := NewMessage(RoleUser, []ContentBlock{{Type: ContentText, Text: rt}})
				if mErr != nil {
					return mErr
				}
				req.Messages = append(req.Messages, m)
				return nil
			}
			return cur.ReadArray(func(_ int) error {
				return decodeResponsesInputItem(&cur, &req.Messages)
			})
		case "instructions":
			if cur.TryConsumeNull() {
				return nil
			}
			s, e := cur.ReadString()
			req.Instructions = &s
			return e
		case "stream":
			v, e := cur.ReadBool()
			req.Stream = v
			req.IncludeUsage = v // OpenAI Responses always streams usage when stream=true
			return e
		case "max_output_tokens":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadInt()
			req.MaxTokens = &v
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
		case "tools":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadArray(func(_ int) error {
				t, e := decodeResponsesTool(&cur)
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
			tc, e := decodeResponsesToolChoice(&cur)
			req.ToolChoice = tc
			return e
		case "parallel_tool_calls":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadBool()
			req.ParallelToolCalls = &v
			return e
		case "include", "reasoning", "text", "service_tier", "prompt_cache_key", "prompt_cache_options", "client_metadata", "stream_options", "metadata", "safety_identifier", "prompt_cache_retention", "truncation":
			if req.OpenAIResponsesOptions == nil {
				req.OpenAIResponsesOptions = &OpenAIResponsesRequestOptions{}
			}
			return decodeOpenAIResponsesOption(&cur, req.OpenAIResponsesOptions, string(key))
		case "previous_response_id":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadString()
			req.State.PreviousResponseID = v
			return e
		case "store":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadBool()
			req.State.Store = &v
			return e
		case "background":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadBool()
			req.State.Background = &v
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
	if (seen & (reqModel | reqInput)) != (reqModel | reqInput) {
		return nil, NewInvalidRequestError("model and input are required", "input")
	}
	return req, nil
}

func decodeOpenAIResponsesOption(cur *jsonx.Cursor, options *OpenAIResponsesRequestOptions, field string) error {
	if cur.TryConsumeNull() {
		return nil
	}
	raw, err := cur.ReadRawValue()
	if err != nil {
		return err
	}
	first := raw[0]
	switch field {
	case "include":
		if first != '[' {
			return NewInvalidRequestError("expected array", field)
		}
		array := jsonx.NewCursor(raw)
		if err := array.ReadArray(func(_ int) error {
			if _, err := array.ReadString(); err != nil {
				return NewInvalidRequestError("include entries must be strings", field)
			}
			return nil
		}); err != nil {
			return err
		}
	case "reasoning", "text", "prompt_cache_options", "client_metadata", "stream_options", "metadata":
		if first != '{' {
			return NewInvalidRequestError("expected object", field)
		}
	case "service_tier", "prompt_cache_key", "safety_identifier", "prompt_cache_retention", "truncation":
		if first != '"' {
			return NewInvalidRequestError("expected string", field)
		}
	}
	setOpenAIResponsesOption(options, field, raw)
	return nil
}

func setOpenAIResponsesOption(options *OpenAIResponsesRequestOptions, field string, raw []byte) {
	switch field {
	case "include":
		options.Include = raw
	case "reasoning":
		options.Reasoning = raw
	case "text":
		options.Text = raw
	case "service_tier":
		options.ServiceTier = raw
	case "prompt_cache_key":
		options.PromptCacheKey = raw
	case "prompt_cache_options":
		options.PromptCacheOptions = raw
	case "client_metadata":
		options.ClientMetadata = raw
	case "stream_options":
		options.StreamOptions = raw
	case "metadata":
		options.Metadata = raw
	case "safety_identifier":
		options.SafetyIdentifier = raw
	case "prompt_cache_retention":
		options.PromptCacheRetention = raw
	case "truncation":
		options.Truncation = raw
	}
}

func decodeResponsesInputItem(cur *jsonx.Cursor, msgs *[]Message) error {
	var itemType, roleStr, callID, fnName, idStr, statusStr, encContent, phase string
	var argsRaw []byte
	var contentBlocks []ContentBlock
	var outputBlocks []ContentBlock
	var summaryTexts []string
	var contentTexts []string
	var rawContent []byte

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := cur.ReadString()
			itemType = v
			return e
		case "role":
			v, e := cur.ReadString()
			roleStr = v
			return e
		case "id":
			v, e := cur.ReadString()
			idStr = v
			return e
		case "status":
			v, e := cur.ReadString()
			statusStr = v
			return e
		case "phase":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadString()
			phase = v
			return e
		case "call_id":
			v, e := cur.ReadString()
			callID = v
			return e
		case "name":
			v, e := cur.ReadString()
			fnName = v
			return e
		case "arguments":
			v, e := cur.ReadString()
			argsRaw = []byte(v)
			return e
		case "encrypted_content":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadString()
			encContent = v
			return e
		case "summary":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadArray(func(_ int) error {
				var txt string
				e := cur.ReadObject(func(sk []byte) error {
					switch string(sk) {
					case "type":
						_, e2 := cur.ReadString()
						return e2
					case "text":
						v, e2 := cur.ReadString()
						txt = v
						return e2
					default:
						return NewInvalidRequestError("unknown field "+string(sk)+" in reasoning.summary", "input")
					}
				})
				if e == nil {
					summaryTexts = append(summaryTexts, txt)
				}
				return e
			})
		case "content":
			if cur.TryConsumeNull() {
				return nil
			}
			raw, e := cur.ReadRawValue()
			rawContent = raw
			return e
		case "output":
			b, ok := cur.Peek()
			if !ok {
				return NewInvalidRequestError("unexpected EOF in function_call_output", "input")
			}
			if b == '"' {
				rt, e := cur.ReadRawText()
				if e == nil {
					outputBlocks = append(outputBlocks, ContentBlock{Type: ContentText, Text: rt})
				}
				return e
			}
			return cur.ReadArray(func(_ int) error {
				part, e := decodeResponsesContentPart(cur)
				if e == nil {
					outputBlocks = append(outputBlocks, part)
				}
				return e
			})
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in input item", "input")
		}
	})
	if err != nil {
		return err
	}

	if itemType == "" && roleStr != "" {
		itemType = "message"
	}

	// The content shape depends on type, which may follow content in a JSON object.
	// Keep a borrowed slice until the discriminator is known.
	if rawContent != nil {
		contentCur := jsonx.NewCursor(rawContent)
		if itemType == "reasoning" {
			contentTexts = make([]string, 0)
			err = contentCur.ReadArray(func(_ int) error {
				var text, partType string
				e := contentCur.ReadObject(func(key []byte) error {
					switch string(key) {
					case "type":
						v, e := contentCur.ReadString()
						partType = v
						return e
					case "text":
						v, e := contentCur.ReadString()
						text = v
						return e
					default:
						return NewInvalidRequestError("unknown field "+string(key)+" in reasoning.content", "input")
					}
				})
				if e != nil {
					return e
				}
				if partType != "reasoning_text" {
					return NewInvalidRequestError("reasoning content requires type='reasoning_text'", "input")
				}
				contentTexts = append(contentTexts, text)
				return nil
			})
		} else if b, _ := contentCur.Peek(); b == '"' {
			var text RawText
			text, err = contentCur.ReadRawText()
			contentBlocks = append(contentBlocks, ContentBlock{Type: ContentText, Text: text})
		} else {
			err = contentCur.ReadArray(func(_ int) error {
				part, e := decodeResponsesContentPart(&contentCur)
				if e == nil {
					contentBlocks = append(contentBlocks, part)
				}
				return e
			})
		}
		if err != nil {
			return err
		}
	}

	switch itemType {
	case "message":
		var role Role
		switch roleStr {
		case "system":
			role = RoleSystem
		case "developer":
			role = RoleDeveloper
		case "user":
			role = RoleUser
		case "assistant":
			role = RoleAssistant
		default:
			return NewInvalidRequestError("unsupported message role "+roleStr, "input")
		}
		m, mErr := NewMessage(role, contentBlocks)
		if mErr != nil {
			return mErr
		}
		if phase != "" && role != RoleAssistant {
			return NewInvalidRequestError("Responses message phase is only valid for assistant messages", "input")
		}
		m.OpenAIResponsesPhase = phase
		for i := range m.Content {
			m.Content[i].OpenAIResponsesPhase = phase
		}
		*msgs = append(*msgs, m)
		return nil
	case "function_call":
		m, mErr := NewMessage(RoleAssistant, []ContentBlock{{
			Type:       ContentToolCall,
			ToolCallID: callID,
			ToolName:   fnName,
			Arguments:  argsRaw,
		}})
		if mErr != nil {
			return mErr
		}
		*msgs = append(*msgs, m)
		return nil
	case "function_call_output":
		if callID == "" {
			return NewInvalidRequestError("function_call_output requires call_id", "input")
		}
		m, mErr := NewMessage(RoleTool, []ContentBlock{{
			Type:       ContentToolResult,
			ToolCallID: callID,
			SubBlocks:  outputBlocks,
		}})
		if mErr != nil {
			return mErr
		}
		*msgs = append(*msgs, m)
		return nil
	case "reasoning":
		humanText := strings.Join(summaryTexts, "") + strings.Join(contentTexts, "")
		m, mErr := NewMessage(RoleAssistant, []ContentBlock{{
			Type:     ContentThinking,
			Thinking: humanText,
			Replay: ThinkingReplay{
				Source:           ThinkingSourceOpenAIResponses,
				ID:               idStr,
				Summary:          summaryTexts,
				Content:          contentTexts,
				EncryptedContent: encContent,
				Status:           statusStr,
			},
		}})
		if mErr != nil {
			return mErr
		}
		*msgs = append(*msgs, m)
		return nil
	default:
		return NewInvalidRequestError("unsupported input item type "+itemType, "input")
	}
}

func decodeResponsesContentPart(cur *jsonx.Cursor) (ContentBlock, error) {
	var partType, imgURL, detail, fileData, fileURL, filename string
	var text RawText
	var annotations []byte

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
			v, e := cur.ReadString()
			imgURL = v
			return e
		case "detail":
			v, e := cur.ReadString()
			detail = v
			return e
		case "file_data":
			v, e := cur.ReadString()
			fileData = v
			return e
		case "file_url":
			v, e := cur.ReadString()
			fileURL = v
			return e
		case "filename":
			v, e := cur.ReadString()
			filename = v
			return e
		case "annotations":
			if cur.TryConsumeNull() {
				return NewInvalidRequestError("annotations must be an array", "annotations")
			}
			raw, e := cur.ReadRawValue()
			if e != nil {
				return e
			}
			if err := validateResponsesAnnotationArray(raw); err != nil {
				return err
			}
			annotations = raw
			return nil
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in responses content part", "input")
		}
	})
	if err != nil {
		return ContentBlock{}, err
	}

	switch partType {
	case "input_text", "text":
		if annotations != nil {
			return ContentBlock{}, NewInvalidRequestError("annotations are only supported on output_text", "annotations")
		}
		return ContentBlock{Type: ContentText, Text: text}, nil
	case "output_text":
		return ContentBlock{Type: ContentText, Text: text, OpenAIResponsesAnnotations: annotations}, nil
	case "refusal":
		if annotations != nil {
			return ContentBlock{}, NewInvalidRequestError("annotations are only supported on output_text", "annotations")
		}
		return ContentBlock{Type: ContentRefusal, Text: text}, nil
	case "input_image":
		if annotations != nil {
			return ContentBlock{}, NewInvalidRequestError("annotations are only supported on output_text", "annotations")
		}
		return ContentBlock{Type: ContentImage, Media: parseDataOrRemoteURL(imgURL), Detail: detail}, nil
	case "input_file":
		if annotations != nil {
			return ContentBlock{}, NewInvalidRequestError("annotations are only supported on output_text", "annotations")
		}
		var media MediaSource
		if fileData != "" {
			media = parseDataOrRemoteURL(fileData)
			if media.Kind == MediaURL {
				media = MediaSource{Kind: MediaBase64, MIMEType: "application/pdf", Data: fileData}
			}
		} else {
			media = MediaSource{Kind: MediaURL, URL: fileURL}
		}
		return ContentBlock{Type: ContentFile, Media: media, Filename: filename}, nil
	default:
		return ContentBlock{}, NewInvalidRequestError("unsupported responses content part type "+partType, "input")
	}
}

func validateResponsesAnnotationArray(raw []byte) error {
	_, err := responsesAnnotationValues(raw)
	return err
}

func validateResponsesAnnotationValue(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, NewInvalidRequestError("annotation value is required", "annotation")
	}
	cursor := jsonx.NewCursor(raw)
	first, ok := cursor.Peek()
	if !ok || (first != '{' && first != 'n') {
		return nil, NewInvalidRequestError("annotation must be an object or null", "annotation")
	}
	value, err := cursor.ReadRawValue()
	if err != nil {
		return nil, err
	}
	if err := cursor.ExpectEOF(); err != nil {
		return nil, err
	}
	return value, nil
}

func responsesAnnotationValues(raw []byte) ([][]byte, error) {
	if raw == nil {
		return nil, nil
	}
	cursor := jsonx.NewCursor(raw)
	first, ok := cursor.Peek()
	if !ok || first != '[' {
		return nil, NewInvalidRequestError("annotations must be an array", "annotations")
	}
	var annotations [][]byte
	err := cursor.ReadArray(func(_ int) error {
		value, err := cursor.ReadRawValue()
		if err != nil {
			return err
		}
		if _, err := validateResponsesAnnotationValue(value); err != nil {
			return NewInvalidRequestError("annotation entries must be objects or null", "annotations")
		}
		annotations = append(annotations, value)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return annotations, nil
}

func appendResponsesAnnotation(existing, annotation []byte) ([]byte, error) {
	values, err := responsesAnnotationValues(existing)
	if err != nil {
		return nil, err
	}
	annotation, err = validateResponsesAnnotationValue(annotation)
	if err != nil {
		return nil, err
	}
	values = append(values, annotation)
	result := []byte{'['}
	for index, value := range values {
		if index > 0 {
			result = append(result, ',')
		}
		result = append(result, value...)
	}
	result = append(result, ']')
	return result, nil
}

func responsesAnnotationCount(raw []byte) int {
	values, err := responsesAnnotationValues(raw)
	if err != nil {
		return 0
	}
	return len(values)
}

func decodeResponsesTool(cur *jsonx.Cursor) (Tool, error) {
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
		case "parameters":
			p, e := sub.ReadRawValue()
			out.Parameters = p
			return e
		case "strict":
			if sub.TryConsumeNull() {
				return nil
			}
			v, e := sub.ReadBool()
			out.Strict = &v
			return e
		default:
			if tType == "function" {
				return NewInvalidRequestError("unknown field "+string(key)+" in responses function tool", "tools")
			}
			return sub.SkipValue()
		}
	}); err != nil {
		return Tool{}, err
	}

	switch tType {
	case "function":
		if out.Name == "" {
			return Tool{}, NewInvalidRequestError("function tool requires name", "tools")
		}
		out.Type = ToolFunction
	case "web_search", "web_search_preview":
		out.Type = ToolWebSearch
	case "file_search":
		out.Type = ToolFileSearch
	case "computer_use_preview":
		out.Type = ToolComputerUse
	case "code_interpreter":
		out.Type = ToolCodeInterpreter
	default:
		return Tool{}, NewInvalidRequestError("unsupported tool type "+tType, "tools")
	}
	return out, nil
}

func decodeResponsesToolChoice(cur *jsonx.Cursor) (ToolChoice, error) {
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
	var tcType, name string
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "type":
			v, e := cur.ReadString()
			tcType = v
			return e
		case "name":
			v, e := cur.ReadString()
			name = v
			return e
		default:
			return NewInvalidRequestError("unknown field "+string(key)+" in tool_choice", "tool_choice")
		}
	})
	if err != nil {
		return ToolChoice{}, err
	}
	if tcType == "function" && name != "" {
		return ToolChoice{Mode: ToolChoiceTool, Name: name}, nil
	}
	return ToolChoice{}, NewInvalidRequestError("unsupported tool_choice object", "tool_choice")
}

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

func decodeOpenAIResponsesResponse(body []byte) (*Response, error) {
	cur := jsonx.NewCursor(body)
	resp := &Response{
		Message:      Message{Role: RoleAssistant},
		FinishReason: FinishStop,
	}
	var status string
	var statusSeen bool
	var statusNull bool
	var hasToolCall bool
	var errorBody []byte
	var errorSeen bool
	var incompleteDetails []byte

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
		case "status":
			statusSeen = true
			if cur.TryConsumeNull() {
				statusNull = true
				return nil
			}
			v, e := cur.ReadString()
			status = v
			return e
		case "output":
			return cur.ReadArray(func(_ int) error {
				var msgs []Message
				if e := decodeResponsesInputItem(&cur, &msgs); e != nil {
					return e
				}
				for _, m := range msgs {
					if m.OpenAIResponsesPhase != "" && resp.Message.OpenAIResponsesPhase == "" {
						resp.Message.OpenAIResponsesPhase = m.OpenAIResponsesPhase
					}
					for _, b := range m.Content {
						if b.Type == ContentToolCall {
							hasToolCall = true
						}
						resp.Message.Content = append(resp.Message.Content, b)
					}
				}
				return nil
			})
		case "usage":
			if cur.TryConsumeNull() {
				return nil
			}
			u, e := decodeResponsesUsage(&cur)
			if e == nil {
				resp.Usage = &u
			}
			return e
		case "error":
			if cur.TryConsumeNull() {
				return nil
			}
			errorSeen = true
			raw, e := cur.ReadRawValue()
			errorBody = raw
			return e
		case "incomplete_details":
			raw, e := cur.ReadRawValue()
			incompleteDetails = raw
			return e
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return nil, NewProtocolViolationError(fmt.Sprintf("decode openai_responses response: %v", err))
	}
	details, err := parseOpenAIResponsesIncompleteDetails(incompleteDetails)
	if err != nil {
		return nil, NewProtocolViolationError(fmt.Sprintf("decode openai_responses incomplete_details: %v", err))
	}
	resp.OpenAIResponsesIncompleteDetails = incompleteDetails
	if details.object && status != "" && status != "incomplete" {
		return nil, NewProtocolViolationError("openai_responses incomplete_details requires incomplete status")
	}
	if statusSeen && !statusNull {
		switch status {
		case "completed", "incomplete", "failed":
		case "queued", "in_progress", "cancelled":
			return nil, NewProtocolViolationError(fmt.Sprintf("openai_responses status %q is outside the stateless synchronous scope", status))
		default:
			return nil, NewProtocolViolationError(fmt.Sprintf("openai_responses has an unknown status %q", status))
		}
	}
	if status == "failed" || errorSeen {
		if status != "" && status != "failed" {
			return nil, NewProtocolViolationError("openai_responses error is only valid for a failed response")
		}
		env := ErrorEnvelope{
			StatusCode: 502,
			Type:       "server_error",
			Code:       "response_failed",
			Message:    "OpenAI Responses generation failed",
		}
		if errorBody != nil {
			parsed, parseErr := decodeOpenAIResponseError(502, errorBody)
			if parseErr != nil {
				return nil, parseErr
			}
			env = parsed
		}
		resp.Error = &env
		resp.FinishReason = FinishError
		return resp, nil
	}
	switch {
	case status == "incomplete" || details.object:
		if details.hasReason && details.reason == "content_filter" {
			resp.FinishReason = FinishContentFilter
		} else {
			resp.FinishReason = FinishLength
		}
	case hasToolCall:
		resp.FinishReason = FinishToolCalls
	default:
		resp.FinishReason = FinishStop
	}
	return resp, nil
}

type openAIResponsesIncompleteDetails struct {
	object    bool
	hasReason bool
	reason    string
}

func parseOpenAIResponsesIncompleteDetails(raw []byte) (openAIResponsesIncompleteDetails, error) {
	var details openAIResponsesIncompleteDetails
	if raw == nil {
		return details, nil
	}
	cur := jsonx.NewCursor(raw)
	if cur.TryConsumeNull() {
		return details, cur.ExpectEOF()
	}
	first, ok := cur.Peek()
	if !ok || first != '{' {
		return details, fmt.Errorf("incomplete_details must be an object or null")
	}
	details.object = true
	reasonFieldSeen := false
	err := cur.ReadObject(func(key []byte) error {
		if string(key) != "reason" {
			return cur.SkipValue()
		}
		if reasonFieldSeen {
			return fmt.Errorf("incomplete_details.reason was provided more than once")
		}
		reasonFieldSeen = true
		if cur.TryConsumeNull() {
			return nil
		}
		reason, readErr := cur.ReadString()
		if readErr == nil {
			details.hasReason = true
			details.reason = reason
		}
		return readErr
	})
	if err == nil {
		err = cur.ExpectEOF()
	}
	return details, err
}

func validateResponsesIncompleteDetails(target Protocol, finish FinishReason, raw []byte) error {
	details, err := parseOpenAIResponsesIncompleteDetails(raw)
	if err != nil {
		return NewProtocolViolationError(fmt.Sprintf("invalid OpenAI Responses incomplete_details: %v", err))
	}
	if !details.object {
		return nil
	}

	wantFinish := FinishLength
	if details.hasReason && details.reason == "content_filter" {
		wantFinish = FinishContentFilter
	}
	if finish != wantFinish {
		return NewProtocolViolationError("OpenAI Responses incomplete_details.reason does not match the response finish reason")
	}
	if target == ProtocolOpenAIResponses || !details.hasReason {
		return nil
	}
	if details.reason == "max_output_tokens" {
		return nil
	}
	if (target == ProtocolOpenAIChat || target == ProtocolAnthropicMessages) && details.reason == "content_filter" {
		return nil
	}
	return NewUnsupportedCapabilityError("OpenAI Responses incomplete reason " + details.reason + " cannot be represented in the target protocol")
}

func decodeOpenAIResponseError(statusCode int, body []byte) (ErrorEnvelope, error) {
	env := ErrorEnvelope{
		StatusCode: statusCode,
		Type:       openAIErrorTypeForStatus(statusCode),
	}
	cur := jsonx.NewCursor(body)
	first, ok := cur.Peek()
	if !ok || first != '{' {
		return ErrorEnvelope{}, NewProtocolViolationError("openai_responses response.error must be an object")
	}
	var messageSeen bool
	var codeSeen bool
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "message":
			value, readErr := cur.ReadString()
			if readErr == nil {
				env.Message = value
				messageSeen = true
			}
			return readErr
		case "code":
			value, readErr := cur.ReadString()
			if readErr == nil {
				env.Code = value
				codeSeen = true
			}
			return readErr
		case "type", "param":
			if cur.TryConsumeNull() {
				return nil
			}
			value, readErr := cur.ReadString()
			if readErr != nil {
				return readErr
			}
			if string(key) == "type" {
				env.Type = value
			} else {
				env.Param = value
			}
			return nil
		case "misalignment":
			if cur.TryConsumeNull() {
				return nil
			}
			raw, readErr := cur.ReadRawValue()
			if readErr == nil {
				env.Misalignment = raw
			}
			return readErr
		default:
			return cur.SkipValue()
		}
	})
	if err == nil {
		err = cur.ExpectEOF()
	}
	if err != nil {
		return ErrorEnvelope{}, NewProtocolViolationError(fmt.Sprintf("decode openai_responses response.error: %v", err))
	}
	if !messageSeen || !codeSeen {
		return ErrorEnvelope{}, NewProtocolViolationError("openai_responses response.error requires message and code")
	}
	return env, nil
}

func decodeResponsesUsage(cur *jsonx.Cursor) (Usage, error) {
	var inTok, outTok, cachedTok, cacheWriteTok, reasoningTok uint64
	var totalTok uint64
	var inTokSeen, outTokSeen, totalTokSeen bool
	var cacheWriteSeen bool
	var cacheWriteBreakdown *CacheWriteBreakdown
	err := cur.ReadObject(func(uk []byte) error {
		switch string(uk) {
		case "input_tokens":
			v, e := readUsageTokenCount(cur, "usage.input_tokens")
			inTok = v
			inTokSeen = e == nil
			return e
		case "output_tokens":
			v, e := readUsageTokenCount(cur, "usage.output_tokens")
			outTok = v
			outTokSeen = e == nil
			return e
		case "total_tokens":
			v, e := readUsageTokenCount(cur, "usage.total_tokens")
			totalTok = v
			totalTokSeen = e == nil
			return e
		case "input_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(dk []byte) error {
				switch string(dk) {
				case "cached_tokens":
					v, e := readUsageTokenCount(cur, "usage.input_tokens_details.cached_tokens")
					cachedTok = v
					return e
				case "cache_write_tokens":
					v, e := readUsageTokenCount(cur, "usage.input_tokens_details.cache_write_tokens")
					cacheWriteTok = v
					cacheWriteSeen = e == nil
					return e
				case "cache_write_tokens_details":
					var e error
					cacheWriteBreakdown, e = decodeCacheWriteBreakdown(
						cur, ProtocolOpenAIResponses, "ttl_30m_tokens", "ttl_12h_tokens",
					)
					return e
				default:
					return cur.SkipValue()
				}
			})
		case "output_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(dk []byte) error {
				if string(dk) == "reasoning_tokens" {
					v, e := readUsageTokenCount(cur, "usage.output_tokens_details.reasoning_tokens")
					reasoningTok = v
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
	if !inTokSeen || !outTokSeen || !totalTokSeen {
		return Usage{}, NewProtocolViolationError("OpenAI Responses usage requires input_tokens, output_tokens, and total_tokens")
	}
	if totalTok != inTok+outTok {
		return Usage{}, NewProtocolViolationError("OpenAI Responses total_tokens does not equal input_tokens plus output_tokens")
	}
	if cacheWriteBreakdown != nil {
		breakdownTotal, err := cacheWriteBreakdownTotal(cacheWriteBreakdown)
		if err != nil {
			return Usage{}, err
		}
		if cacheWriteSeen && cacheWriteTok != breakdownTotal {
			return Usage{}, NewProtocolViolationError("OpenAI Responses cache_write_tokens does not match its retention details")
		}
		cacheWriteTok = breakdownTotal
	}
	if cachedTok > inTok || cacheWriteTok > inTok-cachedTok {
		return Usage{}, NewProtocolViolationError("OpenAI Responses cache token details exceed input_tokens")
	}
	if reasoningTok > outTok {
		return Usage{}, NewProtocolViolationError("OpenAI Responses reasoning_tokens exceed output_tokens")
	}
	usage := NormalizeOpenAIUsage(inTok, outTok, cachedTok, cacheWriteTok, reasoningTok)
	usage.CacheWriteBreakdown = cacheWriteBreakdown
	return usage, nil
}

func encodeOpenAIResponsesResponse(resp *Response, dst []byte) ([]byte, error) {
	if err := validateCacheWriteBreakdown(ProtocolOpenAIResponses, resp.Usage); err != nil {
		return nil, err
	}
	if err := validateResponsesAnnotations(resp.Message.Content); err != nil {
		return nil, err
	}
	if err := validateAnthropicStopMetadataForOpenAI(resp.AnthropicStopReason, resp.AnthropicStopSequence, resp.AnthropicStopDetails); err != nil {
		return nil, err
	}
	if hasAnthropicCitations(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("Anthropic text citations cannot be represented in openai_responses")
	}
	if hasAnthropicBlockOptions(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("Anthropic content-block cache control cannot be represented in openai_responses")
	}
	for _, block := range resp.Message.Content {
		if block.Type == ContentThinking && block.Replay.Source == ThinkingSourceAnthropic {
			return nil, NewInvalidRequestError("Anthropic thinking replay cannot be represented in openai_responses", "messages")
		}
	}
	items := ProjectResponsesOutputItems(resp.Message.Content, "")
	for i := range items {
		if items[i].Kind == ResponsesItemMessage && items[i].Phase == "" {
			items[i].Phase = resp.Message.OpenAIResponsesPhase
		}
	}
	status := "completed"
	incompleteDetails := resp.OpenAIResponsesIncompleteDetails
	switch resp.FinishReason {
	case FinishLength, FinishContentFilter:
		status = "incomplete"
		if resp.FinishReason == FinishContentFilter && len(incompleteDetails) == 0 {
			incompleteDetails = []byte(`{"reason":"content_filter"}`)
		}
	case FinishError:
		status = "failed"
	}

	dst = append(dst, `{"id":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.ID)
	dst = append(dst, `,"object":"response","model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.Model)
	dst = append(dst, `,"status":`...)
	dst = jsonx.AppendEscapedJSONString(dst, status)
	if incompleteDetails != nil {
		dst = append(dst, `,"incomplete_details":`...)
		dst = append(dst, incompleteDetails...)
	}
	dst = append(dst, `,"output":[`...)
	for i, item := range items {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = appendResponsesOutputItemJSON(dst, item)
	}
	dst = append(dst, ']')
	if resp.Usage != nil {
		dst = append(dst, `,"usage":`...)
		dst = appendOpenAIResponsesUsage(dst, *resp.Usage)
	}
	dst = append(dst, '}')
	return dst, nil
}

func validateResponsesAnnotations(blocks []ContentBlock) error {
	for _, block := range blocks {
		if len(block.SubBlocks) > 0 && hasOpenAIResponsesAnnotations(block.SubBlocks) {
			return NewUnsupportedCapabilityError("nested text annotations cannot be represented in OpenAI Responses tool output")
		}
		if block.OpenAIResponsesAnnotations != nil {
			if block.Type != ContentText {
				return NewInvalidRequestError("OpenAI Responses annotations are only valid on output text", "annotations")
			}
			if err := validateResponsesAnnotationArray(block.OpenAIResponsesAnnotations); err != nil {
				return err
			}
		}
		if err := validateResponsesAnnotations(block.SubBlocks); err != nil {
			return err
		}
	}
	return nil
}

func appendOpenAIResponsesUsage(dst []byte, u Usage) []byte {
	inTotal := u.OpenAIPromptTotal()
	dst = append(dst, `{"input_tokens":`...)
	dst = strconv.AppendUint(dst, inTotal, 10)
	dst = append(dst, `,"output_tokens":`...)
	dst = strconv.AppendUint(dst, u.OutputTokens, 10)
	dst = append(dst, `,"total_tokens":`...)
	dst = strconv.AppendUint(dst, inTotal+u.OutputTokens, 10)
	dst = append(dst, `,"input_tokens_details":{"cached_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheReadTokens, 10)
	dst = append(dst, `,"cache_write_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheWriteTokens, 10)
	if details := u.CacheWriteBreakdown; details != nil && details.Protocol == ProtocolOpenAIResponses {
		dst = append(dst, `,"cache_write_tokens_details":{"ttl_30m_tokens":`...)
		dst = strconv.AppendUint(dst, details.ShortTTLTokens, 10)
		dst = append(dst, `,"ttl_12h_tokens":`...)
		dst = strconv.AppendUint(dst, details.LongTTLTokens, 10)
		dst = append(dst, '}')
	}
	dst = append(dst, '}')
	dst = append(dst, `,"output_tokens_details":{"reasoning_tokens":`...)
	dst = strconv.AppendUint(dst, u.ReasoningTokens, 10)
	dst = append(dst, '}')
	dst = append(dst, '}')
	return dst
}

// --- Streaming Reader & Writer for openai_responses ---

type openAIResponsesStreamReader struct {
	sse              *SseDecoder
	blockSeq         int
	itemToIdx        map[string]int
	partToIdx        map[string]int
	partTypes        map[string]ContentType
	annotationCounts map[string]int
	messagePhases    map[string]string
	hasTools         bool
	completed        bool
}

func newOpenAIResponsesStreamReader() *openAIResponsesStreamReader {
	return &openAIResponsesStreamReader{
		sse:              NewSseDecoder(),
		itemToIdx:        make(map[string]int),
		partToIdx:        make(map[string]int),
		partTypes:        make(map[string]ContentType),
		annotationCounts: make(map[string]int),
		messagePhases:    make(map[string]string),
	}
}

func (r *openAIResponsesStreamReader) Feed(chunk []byte, emit func(StreamEvent) error) error {
	return r.sse.Feed(chunk, func(event, data []byte) error {
		return r.handleEvent(string(event), data, emit)
	})
}

func (r *openAIResponsesStreamReader) Finish(emit func(StreamEvent) error) error {
	if err := r.sse.Finish(); err != nil {
		return err
	}
	if !r.completed {
		return NewProtocolViolationError("openai_responses SSE stream ended without a terminal event")
	}
	return nil
}

func (r *openAIResponsesStreamReader) handleEvent(eventName string, data []byte, emit func(StreamEvent) error) error {
	if string(data) == "[DONE]" {
		return nil
	}
	if r.completed {
		return NewProtocolViolationError("openai_responses emitted an event after termination")
	}
	cur := jsonx.NewCursor(data)
	switch eventName {
	case "response.created":
		var respID, model string
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "response" {
				return cur.ReadObject(func(rk []byte) error {
					switch string(rk) {
					case "id":
						v, e := cur.ReadString()
						respID = v
						return e
					case "model":
						v, e := cur.ReadString()
						model = v
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.created: %v", err))
		}
		return emit(StreamEvent{Kind: EventResponseStart, ResponseID: respID, Model: model})

	case "response.output_item.added":
		var itemType, itemID, callID, name, status, encContent, phase string
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "item" {
				return cur.ReadObject(func(ik []byte) error {
					switch string(ik) {
					case "type":
						v, e := cur.ReadString()
						itemType = v
						return e
					case "id":
						v, e := cur.ReadString()
						itemID = v
						return e
					case "call_id":
						v, e := cur.ReadString()
						callID = v
						return e
					case "name":
						v, e := cur.ReadString()
						name = v
						return e
					case "status":
						v, e := cur.ReadString()
						status = v
						return e
					case "phase":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						phase = v
						return e
					case "encrypted_content":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						encContent = v
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.output_item.added: %v", err))
		}
		switch itemType {
		case "function_call":
			r.hasTools = true
			bIdx := r.blockSeq
			r.blockSeq++
			r.itemToIdx[itemID] = bIdx
			return emit(StreamEvent{
				Kind:       EventContentBlockStart,
				BlockIndex: bIdx,
				BlockType:  ContentToolCall,
				ToolCallID: callID,
				ToolName:   name,
			})
		case "reasoning":
			bIdx := r.blockSeq
			r.blockSeq++
			r.itemToIdx[itemID] = bIdx
			return emit(StreamEvent{
				Kind:       EventContentBlockStart,
				BlockIndex: bIdx,
				BlockType:  ContentThinking,
				Replay: ThinkingReplay{
					Source:           ThinkingSourceOpenAIResponses,
					ID:               itemID,
					Status:           status,
					EncryptedContent: encContent,
				},
			})
		case "message":
			if phase != "" {
				r.messagePhases[itemID] = phase
			}
		}
		return nil

	case "response.content_part.added":
		var itemID, partType string
		var contentIdx int
		var annotations []byte
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				return e
			case "part":
				return cur.ReadObject(func(pk []byte) error {
					switch string(pk) {
					case "type":
						v, e := cur.ReadString()
						partType = v
						return e
					case "annotations":
						if cur.TryConsumeNull() {
							return NewProtocolViolationError("response.content_part.added annotations must be an array")
						}
						raw, e := cur.ReadRawValue()
						if e != nil {
							return e
						}
						if e := validateResponsesAnnotationArray(raw); e != nil {
							return e
						}
						annotations = raw
						return nil
					default:
						return cur.SkipValue()
					}
				})
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse content_part.added: %v", err))
		}
		bType := ContentText
		if partType == "refusal" {
			bType = ContentRefusal
		}
		bIdx := r.blockSeq
		r.blockSeq++
		r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)] = bIdx
		partKey := fmt.Sprintf("%s:%d", itemID, contentIdx)
		if partType != "output_text" && partType != "refusal" {
			return NewProtocolViolationError("response.content_part.added has an unsupported part type")
		}
		if partType == "refusal" && len(annotations) > 0 {
			return NewProtocolViolationError("response.content_part.added attached annotations to a refusal part")
		}
		r.partTypes[partKey] = bType
		if err := emit(StreamEvent{Kind: EventContentBlockStart, BlockIndex: bIdx, BlockType: bType, OpenAIResponsesPhase: r.messagePhases[itemID]}); err != nil {
			return err
		}
		annotationValues, err := responsesAnnotationValues(annotations)
		if err != nil {
			return err
		}
		r.annotationCounts[partKey] = len(annotationValues)
		for index, annotation := range annotationValues {
			if err := emit(StreamEvent{Kind: EventResponsesAnnotation, BlockIndex: bIdx, Annotation: annotation, AnnotationIndex: index}); err != nil {
				return err
			}
		}
		return nil

	case "response.output_text.annotation.added":
		var itemID string
		var outputIdx, contentIdx, annotationIdx int
		var annotation []byte
		annotationSeen := false
		outputIndexSeen := false
		contentIndexSeen := false
		annotationIndexSeen := false
		itemIDSeen := false
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				itemIDSeen = e == nil
				return e
			case "output_index":
				v, e := cur.ReadInt()
				outputIdx = v
				outputIndexSeen = e == nil
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				contentIndexSeen = e == nil
				return e
			case "annotation_index":
				v, e := cur.ReadInt()
				annotationIdx = v
				annotationIndexSeen = e == nil
				return e
			case "annotation":
				v, e := cur.ReadRawValue()
				annotation = v
				annotationSeen = e == nil
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse output_text.annotation.added: %v", err))
		}
		if !itemIDSeen || itemID == "" || !outputIndexSeen || outputIdx < 0 || !contentIndexSeen || contentIdx < 0 || !annotationIndexSeen || annotationIdx < 0 || !annotationSeen {
			return NewProtocolViolationError("response.output_text.annotation.added is missing a required field")
		}
		annotation, err := validateResponsesAnnotationValue(annotation)
		if err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse output_text.annotation.added annotation: %v", err))
		}
		partKey := fmt.Sprintf("%s:%d", itemID, contentIdx)
		bIdx, ok := r.partToIdx[partKey]
		if !ok {
			return NewProtocolViolationError("response.output_text.annotation.added references an unknown content part")
		}
		if r.partTypes[partKey] != ContentText {
			return NewProtocolViolationError("response.output_text.annotation.added references a non-text content part")
		}
		if annotationIdx != r.annotationCounts[partKey] {
			return NewProtocolViolationError("response output text annotation indexes are not contiguous")
		}
		r.annotationCounts[partKey]++
		return emit(StreamEvent{Kind: EventResponsesAnnotation, BlockIndex: bIdx, Annotation: annotation, AnnotationIndex: annotationIdx})

	case "response.output_text.delta", "response.refusal.delta":
		var itemID, delta string
		var contentIdx int
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				return e
			case "delta":
				v, e := cur.ReadString()
				delta = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse text/refusal delta: %v", err))
		}
		bIdx, ok := r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)]
		if !ok {
			bIdx = r.blockSeq
			r.blockSeq++
			r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)] = bIdx
			bType := ContentText
			if eventName == "response.refusal.delta" {
				bType = ContentRefusal
			}
			if err := emit(StreamEvent{Kind: EventContentBlockStart, BlockIndex: bIdx, BlockType: bType}); err != nil {
				return err
			}
		}
		bType := ContentText
		if eventName == "response.refusal.delta" {
			bType = ContentRefusal
		}
		return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: bIdx, BlockType: bType, TextDelta: delta})

	case "response.content_part.done":
		var itemID string
		var contentIdx int
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse content_part.done: %v", err))
		}
		if bIdx, ok := r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)]; ok {
			return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: bIdx})
		}
		return nil

	case "response.function_call_arguments.delta":
		var itemID, delta string
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "delta":
				v, e := cur.ReadString()
				delta = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse function_call_arguments.delta: %v", err))
		}
		bIdx := r.itemToIdx[itemID]
		return emit(StreamEvent{Kind: EventToolInputDelta, BlockIndex: bIdx, ToolArgsJSON: delta})

	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		var itemID, delta string
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "delta":
				v, e := cur.ReadString()
				delta = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse reasoning delta: %v", err))
		}
		bIdx := r.itemToIdx[itemID]
		return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: bIdx, BlockType: ContentThinking, Thinking: delta})

	case "response.output_item.done":
		var rawItem []byte
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "item" {
				v, e := cur.ReadRawValue()
				rawItem = v
				return e
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse output_item.done: %v", err))
		}
		if len(rawItem) == 0 {
			return NewProtocolViolationError("response.output_item.done is missing item")
		}
		var msgs []Message
		sub := jsonx.NewCursor(rawItem)
		if err := decodeResponsesInputItem(&sub, &msgs); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.output_item.done item: %v", err))
		}
		if len(msgs) == 1 && len(msgs[0].Content) == 1 {
			blk := msgs[0].Content[0]
			switch blk.Type {
			case ContentThinking:
				bIdx := r.itemToIdx[blk.Replay.ID]
				if err := emit(StreamEvent{
					Kind:       EventThinkingBlockCompleted,
					BlockIndex: bIdx,
					BlockType:  ContentThinking,
					Replay:     blk.Replay,
				}); err != nil {
					return err
				}
				return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: bIdx})
			case ContentToolCall:
				var doneItemID string
				sub2 := jsonx.NewCursor(rawItem)
				_ = sub2.ReadObject(func(ik []byte) error {
					if string(ik) == "id" {
						v, e := sub2.ReadString()
						doneItemID = v
						return e
					}
					return sub2.SkipValue()
				})
				if bIdx, ok := r.itemToIdx[doneItemID]; ok {
					return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: bIdx})
				}
			}
		}
		return nil

	case "response.completed", "response.incomplete":
		var respID string
		var usage *Usage
		var incompleteDetails []byte
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "response" {
				return cur.ReadObject(func(rk []byte) error {
					switch string(rk) {
					case "id":
						v, e := cur.ReadString()
						respID = v
						return e
					case "usage":
						if cur.TryConsumeNull() {
							return nil
						}
						u, e := decodeResponsesUsage(&cur)
						if e == nil {
							usage = &u
						}
						return e
					case "incomplete_details":
						raw, e := cur.ReadRawValue()
						incompleteDetails = raw
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response terminal event: %v", err))
		}
		if usage != nil {
			if err := emit(StreamEvent{Kind: EventUsage, Usage: usage}); err != nil {
				return err
			}
		}
		fr := FinishStop
		if eventName == "response.incomplete" {
			fr = FinishLength
			details, err := parseOpenAIResponsesIncompleteDetails(incompleteDetails)
			if err != nil {
				return NewProtocolViolationError(fmt.Sprintf("parse response.incomplete incomplete_details: %v", err))
			}
			if details.hasReason && details.reason == "content_filter" {
				fr = FinishContentFilter
			}
		} else if details, err := parseOpenAIResponsesIncompleteDetails(incompleteDetails); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.completed incomplete_details: %v", err))
		} else if details.object {
			return NewProtocolViolationError("response.completed cannot contain incomplete_details")
		} else if r.hasTools {
			fr = FinishToolCalls
		}
		r.completed = true
		return emit(StreamEvent{Kind: EventResponseCompleted, ResponseID: respID, FinishReason: fr, OpenAIResponsesIncompleteDetails: incompleteDetails})

	case "response.failed":
		r.completed = true
		ev := decodeResponsesFailedError(502, data)
		return emit(StreamEvent{Kind: EventError, Error: &ev})

	case "error":
		r.completed = true
		ev := decodeOpenAIError(502, data)
		return emit(StreamEvent{Kind: EventError, Error: &ev})
	}
	return nil
}

func decodeResponsesFailedError(statusCode int, body []byte) ErrorEnvelope {
	var errorBody []byte
	cur := jsonx.NewCursor(body)
	_ = cur.ReadObject(func(key []byte) error {
		if string(key) != "response" {
			return cur.SkipValue()
		}
		return cur.ReadObject(func(responseKey []byte) error {
			if string(responseKey) != "error" {
				return cur.SkipValue()
			}
			raw, err := cur.ReadRawValue()
			errorBody = raw
			return err
		})
	})
	if errorBody == nil {
		return decodeOpenAIError(statusCode, body)
	}
	return decodeOpenAIError(statusCode, errorBody)
}

type openAIResponsesStreamWriter struct {
	ctx          StreamWriteContext
	respID       string
	sentStart    bool
	outIdx       int
	openMsgIdx   int
	openMsgID    string
	openMsgPhase string
	contentSeq   int
	openParts    map[int]respStreamPart
	openTools    map[int]respStreamItem
	openThink    map[int]respStreamThink
	lastUsage    *Usage
	terminated   bool
	sequence     int
	items        []ResponsesOutputItem
}

type respStreamPart struct {
	msgOutIdx  int
	msgID      string
	contentIdx int
	partType   string
	text       *strings.Builder
}

type respStreamItem struct {
	outIdx int
	itemID string
	callID string
	name   string
	args   *strings.Builder
}

type respStreamThink struct {
	outIdx      int
	itemID      string
	replay      ThinkingReplay
	thinking    *strings.Builder
	finalReplay bool
}

func newOpenAIResponsesStreamWriter(ctx StreamWriteContext) *openAIResponsesStreamWriter {
	return &openAIResponsesStreamWriter{
		ctx:        ctx,
		openMsgIdx: -1,
		openParts:  make(map[int]respStreamPart),
		openTools:  make(map[int]respStreamItem),
		openThink:  make(map[int]respStreamThink),
	}
}

func (w *openAIResponsesStreamWriter) WriteEvent(ev StreamEvent, dst []byte) ([]byte, error) {
	if err := validateStreamCompletion(ProtocolOpenAIResponses, ev); err != nil {
		return nil, err
	}
	if err := validateCacheWriteBreakdown(ProtocolOpenAIResponses, ev.Usage); err != nil {
		return nil, err
	}
	if ev.ResponseID != "" && w.respID == "" {
		w.respID = ev.ResponseID
	}
	id := w.respID
	if id == "" {
		id = "resp_hyperllm"
	}

	switch ev.Kind {
	case EventResponseStart, EventMessageStart:
		if !w.sentStart {
			w.sentStart = true
			p := fmt.Sprintf(`{"type":"response.created","response":{"id":%s,"object":"response","model":%s,"status":"in_progress","output":[]}}`,
				string(jsonx.AppendEscapedJSONString(nil, id)),
				string(jsonx.AppendEscapedJSONString(nil, w.ctx.Model)))
			dst = w.appendFrame(dst, "response.created", []byte(p))
		}
	case EventContentBlockStart:
		switch ev.BlockType {
		case ContentText, ContentRefusal:
			if ev.OpenAIResponsesPhase != "" {
				w.openMsgPhase = ev.OpenAIResponsesPhase
			}
			if w.openMsgIdx < 0 {
				w.openMsgIdx = w.outIdx
				w.outIdx++
				w.openMsgID = fmt.Sprintf("msg_%d", w.openMsgIdx)
				w.contentSeq = 0
				w.items = append(w.items, ResponsesOutputItem{OutputIndex: w.openMsgIdx, Kind: ResponsesItemMessage, ItemID: w.openMsgID})
				phaseField := ""
				if w.openMsgPhase != "" {
					phaseField = fmt.Sprintf(`,"phase":%q`, w.openMsgPhase)
				}
				p := fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":{"type":"message","id":%q,"status":"in_progress","role":"assistant"%s,"content":[]}}`,
					w.openMsgIdx, w.openMsgID, phaseField)
				dst = w.appendFrame(dst, "response.output_item.added", []byte(p))
			}
			partType := "output_text"
			if ev.BlockType == ContentRefusal {
				partType = "refusal"
			}
			ci := w.contentSeq
			w.contentSeq++
			w.openParts[ev.BlockIndex] = respStreamPart{
				msgOutIdx:  w.openMsgIdx,
				msgID:      w.openMsgID,
				contentIdx: ci,
				partType:   partType,
				text:       &strings.Builder{},
			}
			w.items[w.openMsgIdx].Parts = append(w.items[w.openMsgIdx].Parts, ContentBlock{Type: ev.BlockType})
			var partJSON string
			if partType == "refusal" {
				partJSON = `{"type":"refusal","refusal":""}`
			} else {
				partJSON = `{"type":"output_text","text":"","annotations":[]}`
			}
			p := fmt.Sprintf(`{"type":"response.content_part.added","item_id":%q,"output_index":%d,"content_index":%d,"part":%s}`,
				w.openMsgID, w.openMsgIdx, ci, partJSON)
			dst = w.appendFrame(dst, "response.content_part.added", []byte(p))

		case ContentToolCall:
			dst = w.closeOpenMessageIfAny(dst)
			oi := w.outIdx
			w.outIdx++
			itemID := ev.ToolCallID
			if itemID == "" {
				itemID = fmt.Sprintf("fc_%d", oi)
			}
			w.openTools[ev.BlockIndex] = respStreamItem{
				outIdx: oi,
				itemID: itemID,
				callID: ev.ToolCallID,
				name:   ev.ToolName,
				args:   &strings.Builder{},
			}
			w.items = append(w.items, ResponsesOutputItem{OutputIndex: oi, Kind: ResponsesItemFunctionCall, ItemID: itemID,
				Block: ContentBlock{Type: ContentToolCall, ToolCallID: ev.ToolCallID, ToolName: ev.ToolName}})
			p := fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":{"type":"function_call","id":%s,"call_id":%s,"name":%s,"arguments":"","status":"in_progress"}}`,
				oi,
				string(jsonx.AppendEscapedJSONString(nil, itemID)),
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolCallID)),
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolName)))
			dst = w.appendFrame(dst, "response.output_item.added", []byte(p))

		case ContentThinking:
			if ev.Replay.Source == ThinkingSourceAnthropic {
				return nil, NewUnsupportedCapabilityError("Anthropic thinking replay cannot be represented in openai_responses")
			}
			dst = w.closeOpenMessageIfAny(dst)
			oi := w.outIdx
			w.outIdx++
			itemID := ev.Replay.ID
			if itemID == "" {
				itemID = fmt.Sprintf("rs_%d", oi)
			}
			w.openThink[ev.BlockIndex] = respStreamThink{
				outIdx:   oi,
				itemID:   itemID,
				replay:   ev.Replay,
				thinking: &strings.Builder{},
			}
			w.items = append(w.items, ResponsesOutputItem{OutputIndex: oi, Kind: ResponsesItemReasoning, ItemID: itemID,
				Block: ContentBlock{Type: ContentThinking, Replay: ev.Replay}})
			p := fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":{"type":"reasoning","id":%s,"status":"in_progress","summary":[]}}`,
				oi, string(jsonx.AppendEscapedJSONString(nil, itemID)))
			dst = w.appendFrame(dst, "response.output_item.added", []byte(p))
		}

	case EventContentBlockDelta:
		if ev.BlockType == ContentThinking {
			if st, ok := w.openThink[ev.BlockIndex]; ok {
				delta := ev.Thinking
				if delta == "" {
					delta = ev.TextDelta
				}
				st.thinking.WriteString(delta)
				w.openThink[ev.BlockIndex] = st
				p := fmt.Sprintf(`{"type":"response.reasoning_summary_text.delta","item_id":%s,"output_index":%d,"summary_index":0,"delta":%s}`,
					string(jsonx.AppendEscapedJSONString(nil, st.itemID)),
					st.outIdx,
					string(jsonx.AppendEscapedJSONString(nil, delta)))
				dst = w.appendFrame(dst, "response.reasoning_summary_text.delta", []byte(p))
			}
			break
		}
		if part, ok := w.openParts[ev.BlockIndex]; ok {
			part.text.WriteString(ev.TextDelta)
			evName := "response.output_text.delta"
			if part.partType == "refusal" {
				evName = "response.refusal.delta"
			}
			p := fmt.Sprintf(`{"type":%q,"item_id":%q,"output_index":%d,"content_index":%d,"delta":%s}`,
				evName, part.msgID, part.msgOutIdx, part.contentIdx,
				string(jsonx.AppendEscapedJSONString(nil, ev.TextDelta)))
			dst = w.appendFrame(dst, evName, []byte(p))
		}

	case EventCitationsDelta:
		return nil, NewUnsupportedCapabilityError("Anthropic streaming citations cannot be represented in openai_responses")

	case EventResponsesAnnotation:
		part, ok := w.openParts[ev.BlockIndex]
		if !ok || part.partType != "output_text" {
			return nil, NewProtocolViolationError("Responses annotation references an unknown output text part")
		}
		annotation, err := validateResponsesAnnotationValue(ev.Annotation)
		if err != nil {
			return nil, err
		}
		annotations := &w.items[part.msgOutIdx].Parts[part.contentIdx].OpenAIResponsesAnnotations
		index := responsesAnnotationCount(*annotations)
		if ev.AnnotationIndex != index {
			return nil, NewProtocolViolationError("Responses annotation indexes are not contiguous")
		}
		*annotations, err = appendResponsesAnnotation(*annotations, annotation)
		if err != nil {
			return nil, err
		}
		p := fmt.Appendf(nil, `{"type":"response.output_text.annotation.added","item_id":%s,"output_index":%d,"content_index":%d,"annotation_index":%d,"annotation":%s}`,
			jsonx.AppendEscapedJSONString(nil, part.msgID), part.msgOutIdx, part.contentIdx, index, annotation)
		dst = w.appendFrame(dst, "response.output_text.annotation.added", p)

	case EventToolInputDelta:
		if item, ok := w.openTools[ev.BlockIndex]; ok {
			item.args.WriteString(ev.ToolArgsJSON)
			p := fmt.Sprintf(`{"type":"response.function_call_arguments.delta","item_id":%s,"output_index":%d,"delta":%s}`,
				string(jsonx.AppendEscapedJSONString(nil, item.itemID)),
				item.outIdx,
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolArgsJSON)))
			dst = w.appendFrame(dst, "response.function_call_arguments.delta", []byte(p))
		}

	case EventThinkingBlockCompleted:
		if st, ok := w.openThink[ev.BlockIndex]; ok {
			st.replay = ev.Replay
			st.finalReplay = true
			w.openThink[ev.BlockIndex] = st
		}

	case EventContentBlockStop:
		if part, ok := w.openParts[ev.BlockIndex]; ok {
			text := part.text.String()
			w.items[part.msgOutIdx].Parts[part.contentIdx].Text = RawTextFromString(text)
			eventName, field := "response.output_text.done", "text"
			if part.partType == "refusal" {
				eventName, field = "response.refusal.done", "refusal"
			}
			p := fmt.Sprintf(`{"type":%q,"item_id":%q,"output_index":%d,"content_index":%d,%q:%s`,
				eventName, part.msgID, part.msgOutIdx, part.contentIdx, field, jsonx.AppendEscapedJSONString(nil, text))
			if part.partType == "output_text" {
				p += `,"logprobs":[]`
			}
			p += `}`
			dst = w.appendFrame(dst, eventName, []byte(p))
			partJSON := fmt.Sprintf(`{"type":%q,%q:%s}`, part.partType, field, jsonx.AppendEscapedJSONString(nil, text))
			if part.partType == "output_text" {
				annotations := w.items[part.msgOutIdx].Parts[part.contentIdx].OpenAIResponsesAnnotations
				if annotations == nil {
					annotations = []byte("[]")
				}
				partJSON = fmt.Sprintf(`{"type":"output_text","text":%s,"annotations":%s}`, jsonx.AppendEscapedJSONString(nil, text), annotations)
			}
			p = fmt.Sprintf(`{"type":"response.content_part.done","item_id":%q,"output_index":%d,"content_index":%d,"part":%s}`,
				part.msgID, part.msgOutIdx, part.contentIdx, partJSON)
			dst = w.appendFrame(dst, "response.content_part.done", []byte(p))
			delete(w.openParts, ev.BlockIndex)
		}
		if item, ok := w.openTools[ev.BlockIndex]; ok {
			arguments := item.args.String()
			w.items[item.outIdx].Block.Arguments = []byte(arguments)
			p := fmt.Sprintf(`{"type":"response.function_call_arguments.done","item_id":%s,"output_index":%d,"arguments":%s}`,
				jsonx.AppendEscapedJSONString(nil, item.itemID), item.outIdx, jsonx.AppendEscapedJSONString(nil, arguments))
			dst = w.appendFrame(dst, "response.function_call_arguments.done", []byte(p))
			p = fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`,
				item.outIdx, appendResponsesOutputItemJSON(nil, w.items[item.outIdx]))
			dst = w.appendFrame(dst, "response.output_item.done", []byte(p))
			delete(w.openTools, ev.BlockIndex)
		}
		if st, ok := w.openThink[ev.BlockIndex]; ok {
			if !st.finalReplay && st.replay.Summary == nil && st.thinking.Len() > 0 {
				st.replay.Summary = []string{st.thinking.String()}
			}
			if st.replay.Status == "" {
				st.replay.Status = "completed"
			}
			w.items[st.outIdx].Block = ContentBlock{Type: ContentThinking, Thinking: st.thinking.String(), Replay: st.replay}
			for i, text := range st.replay.Summary {
				p := fmt.Sprintf(`{"type":"response.reasoning_summary_text.done","item_id":%s,"output_index":%d,"summary_index":%d,"text":%s}`,
					jsonx.AppendEscapedJSONString(nil, st.itemID), st.outIdx, i, jsonx.AppendEscapedJSONString(nil, text))
				dst = w.appendFrame(dst, "response.reasoning_summary_text.done", []byte(p))
			}
			for i, text := range st.replay.Content {
				p := fmt.Sprintf(`{"type":"response.reasoning_text.done","item_id":%s,"output_index":%d,"content_index":%d,"text":%s}`,
					jsonx.AppendEscapedJSONString(nil, st.itemID), st.outIdx, i, jsonx.AppendEscapedJSONString(nil, text))
				dst = w.appendFrame(dst, "response.reasoning_text.done", []byte(p))
			}
			itemJSON := appendResponsesOutputItemJSON(nil, w.items[st.outIdx])
			p := fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`, st.outIdx, string(itemJSON))
			dst = w.appendFrame(dst, "response.output_item.done", []byte(p))
			delete(w.openThink, ev.BlockIndex)
		}

	case EventUsage:
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}

	case EventResponseCompleted:
		if err := validateAnthropicStopMetadataForOpenAI(ev.AnthropicStopReason, ev.AnthropicStopSequence, ev.AnthropicStopDetails); err != nil {
			return nil, err
		}
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}
		if !w.terminated {
			w.terminated = true
			dst = w.closeOpenMessageIfAny(dst)
			evName := "response.completed"
			status := "completed"
			incompleteDetails := ev.OpenAIResponsesIncompleteDetails
			if ev.FinishReason == FinishLength || ev.FinishReason == FinishContentFilter {
				evName = "response.incomplete"
				status = "incomplete"
				if ev.FinishReason == FinishContentFilter && len(incompleteDetails) == 0 {
					incompleteDetails = []byte(`{"reason":"content_filter"}`)
				}
			}
			var usageField string
			if w.lastUsage != nil {
				usageField = `,"usage":` + string(appendOpenAIResponsesUsage(nil, *w.lastUsage))
			}
			output := []byte{'['}
			for i, item := range w.items {
				if i > 0 {
					output = append(output, ',')
				}
				output = appendResponsesOutputItemJSON(output, item)
			}
			output = append(output, ']')
			incompleteField := ""
			if incompleteDetails != nil {
				incompleteField = `,"incomplete_details":` + string(incompleteDetails)
			}
			p := fmt.Sprintf(`{"type":%q,"response":{"id":%s,"object":"response","model":%s,"status":%q%s,"output":%s%s}}`,
				evName,
				string(jsonx.AppendEscapedJSONString(nil, id)),
				string(jsonx.AppendEscapedJSONString(nil, w.ctx.Model)),
				status,
				incompleteField,
				output,
				usageField)
			dst = w.appendFrame(dst, evName, []byte(p))
			dst = append(dst, FrameOpenAIDone...)
		}

	case EventError:
		if !w.terminated {
			w.terminated = true
			if ev.Error != nil {
				_, errJSON, encodeErr := EncodeError(ProtocolOpenAIResponses, *ev.Error, nil)
				if encodeErr != nil {
					return nil, encodeErr
				}
				dst = w.appendFrame(dst, "error", errJSON)
			}
			dst = append(dst, FrameOpenAIDone...)
		}
	}
	return dst, nil
}

func (w *openAIResponsesStreamWriter) closeOpenMessageIfAny(dst []byte) []byte {
	if w.openMsgIdx < 0 {
		return dst
	}
	p := fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`,
		w.openMsgIdx, appendResponsesOutputItemJSON(nil, w.items[w.openMsgIdx]))
	dst = w.appendFrame(dst, "response.output_item.done", []byte(p))
	w.openMsgIdx = -1
	w.openMsgID = ""
	w.openMsgPhase = ""
	w.contentSeq = 0
	return dst
}

func (w *openAIResponsesStreamWriter) appendFrame(dst []byte, event string, payload []byte) []byte {
	payload = append(payload[:len(payload)-1], `,"sequence_number":`...)
	payload = strconv.AppendInt(payload, int64(w.sequence), 10)
	payload = append(payload, '}')
	w.sequence++
	return AppendSSENamedFrame(dst, event, payload)
}
