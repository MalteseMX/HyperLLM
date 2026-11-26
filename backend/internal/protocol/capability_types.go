package protocol

type Capability uint32

const (
	CapText Capability = 1 << iota
	CapImage
	CapFile
	CapToolCall
	CapToolResult
	CapStreaming
	CapUsage
	CapParallelToolCalls
	CapToolChoiceRequired
	CapThinking
	CapRefusal
	CapDeveloperRole
	CapStatePrevResponseID
	CapStateStore
	CapStateBackground
	CapHostedWebSearch
	CapHostedFileSearch
	CapHostedComputerUse
	CapHostedCodeInterpreter
)

// CapabilitySet is an allocation-free uint32 bitmask of capabilities.
type CapabilitySet uint32

const (
	commonBaseCaps CapabilitySet = CapabilitySet(
		CapText |
			CapImage |
			CapToolCall |
			CapToolResult |
			CapStreaming |
			CapUsage |
			CapParallelToolCalls |
			CapToolChoiceRequired,
	)
)

func (s CapabilitySet) Has(c Capability) bool {
	return (uint32(s) & uint32(c)) != 0
}

func (s CapabilitySet) With(c Capability) CapabilitySet {
	return CapabilitySet(uint32(s) | uint32(c))
}

func (s CapabilitySet) Without(c Capability) CapabilitySet {
	return CapabilitySet(uint32(s) &^ uint32(c))
}

func (s CapabilitySet) Intersect(other CapabilitySet) CapabilitySet {
	return CapabilitySet(uint32(s) & uint32(other))
}

func (s CapabilitySet) ContainsAll(required CapabilitySet) bool {
	return (uint32(s) & uint32(required)) == uint32(required)
}

// DefaultCapabilities returns the protocol baseline capabilities (hosted tools off by default).
func DefaultCapabilities(p Protocol) CapabilitySet {
	switch p {
	case ProtocolOpenAIChat:
		return commonBaseCaps | CapabilitySet(CapRefusal|CapDeveloperRole)
	case ProtocolOpenAIResponses:
		return commonBaseCaps | CapabilitySet(
			CapFile|
				CapThinking|
				CapRefusal|
				CapDeveloperRole,
		)
	case ProtocolAnthropicMessages:
		return commonBaseCaps | CapabilitySet(CapFile|CapThinking)
	default:
		return 0
	}
}

// SupportedCapabilities returns the capabilities enabled in the stateless conversion scope.
func SupportedCapabilities(p Protocol) CapabilitySet {
	return DefaultCapabilities(p)
}
