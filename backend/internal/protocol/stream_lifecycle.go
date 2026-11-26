package protocol

// validateStreamCompletion enforces terminal event fields shared by all
// protocol stream writers.
func validateStreamCompletion(target Protocol, ev StreamEvent) error {
	if ev.OpenAIResponsesIncompleteDetails != nil && ev.Kind != EventResponseCompleted {
		return NewProtocolViolationError("Responses incomplete_details is only valid on a response completion event")
	}
	if ev.Kind != EventResponseCompleted {
		return nil
	}
	if ev.FinishReason == FinishError && !hasNativeAnthropicErrorStopReason(ev.FinishReason, ev.AnthropicStopReason) {
		return NewProtocolViolationError("stream completion with finish_reason error requires an error event")
	}
	return validateResponsesIncompleteDetails(target, ev.FinishReason, ev.OpenAIResponsesIncompleteDetails)
}

func hasNativeAnthropicErrorStopReason(finish FinishReason, reason string) bool {
	return finish == FinishError && reason != "" && mapAnthropicStopReason(reason) == FinishError
}
