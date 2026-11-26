package protocol

import (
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
