package protocol

import "github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"

func hasAnthropicRequestOptions(options *AnthropicRequestOptions) bool {
	return options != nil && (options.CacheControl != nil || options.Thinking != nil || options.Metadata != nil || options.OutputConfig != nil)
}

func hasOpenAIResponsesRequestOptions(options *OpenAIResponsesRequestOptions) bool {
	return options != nil && (options.Include != nil || options.Reasoning != nil || options.Text != nil ||
		options.ServiceTier != nil || options.PromptCacheKey != nil || options.PromptCacheOptions != nil ||
		options.ClientMetadata != nil || options.StreamOptions != nil || options.Metadata != nil ||
		options.SafetyIdentifier != nil || options.PromptCacheRetention != nil || options.Truncation != nil)
}

func hasAnthropicToolOptions(options *AnthropicToolOptions) bool {
	return options != nil && (options.CacheControl != nil || options.InputExamples != nil || options.EagerInputStreaming != nil)
}

func hasAnthropicBlockOptions(blocks []ContentBlock) bool {
	for _, block := range blocks {
		if block.AnthropicCacheControl != nil || hasAnthropicBlockOptions(block.SubBlocks) {
			return true
		}
	}
	return false
}

func hasAnthropicCitations(blocks []ContentBlock) bool {
	for _, block := range blocks {
		if block.AnthropicCitations != nil || hasAnthropicCitations(block.SubBlocks) {
			return true
		}
	}
	return false
}

func hasOpenAIResponsesAnnotations(blocks []ContentBlock) bool {
	for _, block := range blocks {
		if block.OpenAIResponsesAnnotations != nil {
			annotations, err := responsesAnnotationValues(block.OpenAIResponsesAnnotations)
			if err != nil || len(annotations) > 0 {
				return true
			}
		}
		if hasOpenAIResponsesAnnotations(block.SubBlocks) {
			return true
		}
	}
	return false
}

func hasOpenAIResponsesPhase(messages []Message) bool {
	for _, message := range messages {
		if message.OpenAIResponsesPhase != "" {
			return true
		}
		for _, block := range message.Content {
			if block.OpenAIResponsesPhase != "" {
				return true
			}
		}
	}
	return false
}

func validateAnthropicStopMetadataForOpenAI(reason string, sequence *string, details []byte) error {
	switch reason {
	case "", "end_turn", "stop_sequence", "max_tokens", "tool_use", "refusal":
	default:
		return NewUnsupportedCapabilityError("Anthropic stop reason " + reason + " cannot be represented in an OpenAI response")
	}
	if sequence != nil || hasNonNullJSONValue(details) {
		return NewUnsupportedCapabilityError("Anthropic stop sequence metadata cannot be represented in an OpenAI response")
	}
	return nil
}

func hasNonNullJSONValue(raw []byte) bool {
	if raw == nil {
		return false
	}
	cursor := jsonx.NewCursor(raw)
	if !cursor.TryConsumeNull() {
		return true
	}
	return cursor.ExpectEOF() != nil
}
