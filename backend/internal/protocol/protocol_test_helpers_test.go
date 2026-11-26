package protocol

var allProtocols = []Protocol{
	ProtocolOpenAIChat,
	ProtocolOpenAIResponses,
	ProtocolAnthropicMessages,
}

func completionStreamFixture(p Protocol) []byte {
	switch p {
	case ProtocolOpenAIChat:
		wire := AppendSSEDataFrame(nil, []byte(`{"id":"chatcmpl_1","model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"},"finish_reason":null}]}`))
		wire = AppendSSEDataFrame(wire, []byte(`{"id":"chatcmpl_1","model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`))
		return append(wire, FrameOpenAIDone...)
	case ProtocolOpenAIResponses:
		wire := AppendSSENamedFrame(nil, "response.created", []byte(`{"type":"response.created","response":{"id":"resp_1","model":"m"}}`))
		return AppendSSENamedFrame(wire, "response.completed", []byte(`{"type":"response.completed","response":{"id":"resp_1","status":"completed"}}`))
	default:
		wire := AppendSSENamedFrame(nil, "message_start", []byte(`{"type":"message_start","message":{"id":"msg_1","model":"m","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`))
		wire = AppendSSENamedFrame(wire, "message_delta", []byte(`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":1}}`))
		return AppendSSENamedFrame(wire, "message_stop", []byte(`{"type":"message_stop"}`))
	}
}
