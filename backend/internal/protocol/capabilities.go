package protocol

import (
	"fmt"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

// Capability identifies one of the 19 protocol/model capabilities tracked by HyperLLM.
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

	hostedToolCaps CapabilitySet = CapabilitySet(
		CapHostedWebSearch |
			CapHostedFileSearch |
			CapHostedComputerUse |
			CapHostedCodeInterpreter,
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
				CapDeveloperRole|
				CapStatePrevResponseID|
				CapStateStore|
				CapStateBackground,
		)
	case ProtocolAnthropicMessages:
		return commonBaseCaps | CapabilitySet(CapFile|CapThinking)
	default:
		return 0
	}
}

// SupportedCapabilities returns all capabilities the protocol wire format can ever carry,
// including opt-in hosted tools on OpenAI Responses and Anthropic Messages.
func SupportedCapabilities(p Protocol) CapabilitySet {
	base := DefaultCapabilities(p)
	if p == ProtocolOpenAIResponses || p == ProtocolAnthropicMessages {
		return base | hostedToolCaps
	}
	return base
}

// ResolveCapabilities computes effective model capabilities:
// defaults + explicit hosted opt-ins intersected with protocol & JSON overrides.
func ResolveCapabilities(p Protocol, capsJSON []byte) (CapabilitySet, error) {
	eff := DefaultCapabilities(p)
	if len(capsJSON) == 0 {
		return eff, nil
	}

	supported := SupportedCapabilities(p)
	cur := jsonx.NewCursor(capsJSON)
	if cur.TryConsumeNull() {
		return eff, cur.ExpectEOF()
	}
	if err := cur.ReadObject(func(key []byte) error {
		capFlag, known := parseCapabilityKey(string(key))
		if !known {
			return cur.SkipValue()
		}
		val, err := cur.ReadBool()
		if err != nil {
			return err
		}
		if val {
			if supported.Has(capFlag) {
				eff = eff.With(capFlag)
			}
		} else {
			eff = eff.Without(capFlag)
		}
		return nil
	}); err != nil {
		return 0, NewInvalidRequestError(fmt.Sprintf("invalid capabilities_json: %v", err), "capabilities")
	}
	if err := cur.ExpectEOF(); err != nil {
		return 0, NewInvalidRequestError(fmt.Sprintf("invalid capabilities_json: %v", err), "capabilities")
	}
	return eff.Intersect(supported), nil
}

func parseCapabilityKey(key string) (Capability, bool) {
	switch key {
	case "text", "TEXT":
		return CapText, true
	case "image", "IMAGE":
		return CapImage, true
	case "file", "FILE":
		return CapFile, true
	case "tool_call", "TOOL_CALL":
		return CapToolCall, true
	case "tool_result", "TOOL_RESULT":
		return CapToolResult, true
	case "streaming", "STREAMING":
		return CapStreaming, true
	case "usage", "USAGE":
		return CapUsage, true
	case "parallel_tool_calls", "PARALLEL_TOOL_CALLS":
		return CapParallelToolCalls, true
	case "tool_choice_required", "TOOL_CHOICE_REQUIRED":
		return CapToolChoiceRequired, true
	case "thinking", "THINKING":
		return CapThinking, true
	case "refusal", "REFUSAL":
		return CapRefusal, true
	case "developer_role", "DEVELOPER_ROLE":
		return CapDeveloperRole, true
	case "state_previous_response_id", "previous_response_id", "STATE_PREVIOUS_RESPONSE_ID":
		return CapStatePrevResponseID, true
	case "state_store", "store", "STATE_STORE":
		return CapStateStore, true
	case "state_background", "background", "STATE_BACKGROUND":
		return CapStateBackground, true
	case "hosted_web_search", "web_search", "HOSTED_WEB_SEARCH":
		return CapHostedWebSearch, true
	case "hosted_file_search", "file_search", "HOSTED_FILE_SEARCH":
		return CapHostedFileSearch, true
	case "hosted_computer_use", "computer_use", "HOSTED_COMPUTER_USE":
		return CapHostedComputerUse, true
	case "hosted_code_interpreter", "code_interpreter", "HOSTED_CODE_INTERPRETER":
		return CapHostedCodeInterpreter, true
	default:
		return 0, false
	}
}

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
	if req.State.PreviousResponseID != "" && !caps.Has(CapStatePrevResponseID) {
		return NewUnsupportedCapabilityError("previous_response_id is not supported by target model")
	}
	if req.State.Store != nil && !caps.Has(CapStateStore) {
		return NewUnsupportedCapabilityError("state store flag is not supported by target model")
	}
	if req.State.Background != nil && !caps.Has(CapStateBackground) {
		return NewUnsupportedCapabilityError("background mode is not supported by target model")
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
