package protocol

import (
	"fmt"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

// ResolveCapabilities computes effective model capabilities from protocol defaults
// and JSON overrides within the stateless conversion scope.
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
