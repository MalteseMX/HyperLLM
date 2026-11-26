package protocol

// ValidateRequestCapabilities checks whether req only uses features permitted by caps.
func ValidateRequestCapabilities(req *Request, caps CapabilitySet) error {
	if req == nil {
		return NewInvalidRequestError("request is required", "")
	}
	if req.Stream && !caps.Has(CapStreaming) {
		return NewUnsupportedCapabilityError("streaming is not supported by target model")
	}
	if req.ParallelToolCalls != nil && *req.ParallelToolCalls && !caps.Has(CapParallelToolCalls) {
		return NewUnsupportedCapabilityError("parallel_tool_calls is not supported by target model")
	}
	if req.ToolChoice.Mode == ToolChoiceRequired && !caps.Has(CapToolChoiceRequired) {
		return NewUnsupportedCapabilityError("required tool_choice is not supported by target model")
	}
	if err := validateStatelessRequest(req); err != nil {
		return err
	}

	for _, t := range req.Tools {
		switch t.Type {
		case ToolFunction:
			if !caps.Has(CapToolCall) {
				return NewUnsupportedCapabilityError("tool calls are not supported by target model")
			}
		case ToolWebSearch:
			if !caps.Has(CapHostedWebSearch) {
				return NewUnsupportedCapabilityError("hosted web_search tool is not enabled for target model")
			}
		case ToolFileSearch:
			if !caps.Has(CapHostedFileSearch) {
				return NewUnsupportedCapabilityError("hosted file_search tool is not enabled for target model")
			}
		case ToolComputerUse:
			if !caps.Has(CapHostedComputerUse) {
				return NewUnsupportedCapabilityError("hosted computer_use tool is not enabled for target model")
			}
		case ToolCodeInterpreter:
			if !caps.Has(CapHostedCodeInterpreter) {
				return NewUnsupportedCapabilityError("hosted code_interpreter tool is not enabled for target model")
			}
		}
	}

	for _, msg := range req.Messages {
		if msg.Role == RoleDeveloper && !caps.Has(CapDeveloperRole) {
			return NewUnsupportedCapabilityError("developer role is not supported by target model")
		}
		for _, blk := range msg.Content {
			if err := validateBlockCapability(blk, caps); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBlockCapability(blk ContentBlock, caps CapabilitySet) error {
	switch blk.Type {
	case ContentText:
		if !caps.Has(CapText) {
			return NewUnsupportedCapabilityError("text content is not supported by target model")
		}
	case ContentImage:
		if !caps.Has(CapImage) {
			return NewUnsupportedCapabilityError("image content is not supported by target model")
		}
	case ContentFile:
		if !caps.Has(CapFile) {
			return NewUnsupportedCapabilityError("file content is not supported by target model")
		}
	case ContentToolCall:
		if !caps.Has(CapToolCall) {
			return NewUnsupportedCapabilityError("tool_call blocks are not supported by target model")
		}
	case ContentToolResult:
		if !caps.Has(CapToolResult) {
			return NewUnsupportedCapabilityError("tool_result blocks are not supported by target model")
		}
		for _, sub := range blk.SubBlocks {
			if err := validateBlockCapability(sub, caps); err != nil {
				return err
			}
		}
	case ContentThinking:
		if !caps.Has(CapThinking) {
			return NewUnsupportedCapabilityError("thinking blocks are not supported by target model")
		}
	case ContentRefusal:
		if !caps.Has(CapRefusal) {
			return NewUnsupportedCapabilityError("refusal blocks are not supported by target model")
		}
	}
	return nil
}
