// Package protocol contains canonical representations and protocol adapters.
package protocol

// Protocol identifies an inference wire protocol.
type Protocol string

const (
	ProtocolOpenAIChat        Protocol = "openai_chat"
	ProtocolOpenAIResponses   Protocol = "openai_responses"
	ProtocolAnthropicMessages Protocol = "anthropic_messages"
)

// InboundPath returns the gateway HTTP route path for the protocol.
func (p Protocol) InboundPath() string {
	switch p {
	case ProtocolOpenAIChat:
		return "/v1/chat/completions"
	case ProtocolOpenAIResponses:
		return "/v1/responses"
	case ProtocolAnthropicMessages:
		return "/v1/messages"
	default:
		return ""
	}
}

// UpstreamPath returns the relative path appended to a normalized provider base_url.
func (p Protocol) UpstreamPath() string {
	switch p {
	case ProtocolOpenAIChat:
		return "/chat/completions"
	case ProtocolOpenAIResponses:
		return "/responses"
	case ProtocolAnthropicMessages:
		return "/messages"
	default:
		return ""
	}
}
