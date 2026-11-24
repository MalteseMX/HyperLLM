package protocol

import (
	"errors"
	"fmt"
	"testing"
)

func TestServerHostedToolsAreRejectedInStatelessScope(t *testing.T) {
	toolTypes := []ToolType{
		ToolWebSearch,
		ToolFileSearch,
		ToolComputerUse,
		ToolCodeInterpreter,
	}
	for _, toolType := range toolTypes {
		t.Run(fmt.Sprintf("type_%d", toolType), func(t *testing.T) {
			req := &Request{Model: "m", Tools: []Tool{{Type: toolType}}}
			for _, target := range allProtocols {
				if _, err := EncodeRequest(target, req, nil); !errors.Is(err, ErrUnsupportedCapability) {
					t.Fatalf("%s accepted hosted tool type %d: %v", target, toolType, err)
				}
			}
			for _, caps := range []CapabilitySet{
				DefaultCapabilities(ProtocolOpenAIResponses),
				DefaultCapabilities(ProtocolAnthropicMessages),
			} {
				if err := ValidateRequestCapabilities(req, caps); !errors.Is(err, ErrUnsupportedCapability) {
					t.Fatalf("capabilities accepted hosted tool type %d: %v", toolType, err)
				}
			}
		})
	}
}

func TestServerHostedToolsAreRejectedWhenDecoded(t *testing.T) {
	cases := []struct {
		protocol Protocol
		body     string
	}{
		{
			protocol: ProtocolOpenAIResponses,
			body:     `{"model":"m","input":[],"tools":[{"type":"web_search_preview"}]}`,
		},
		{
			protocol: ProtocolOpenAIResponses,
			body:     `{"model":"m","input":[],"tools":[{"type":"file_search"}]}`,
		},
		{
			protocol: ProtocolOpenAIResponses,
			body:     `{"model":"m","input":[],"tools":[{"type":"computer_use_preview"}]}`,
		},
		{
			protocol: ProtocolOpenAIResponses,
			body:     `{"model":"m","input":[],"tools":[{"type":"code_interpreter"}]}`,
		},
		{
			protocol: ProtocolAnthropicMessages,
			body:     `{"model":"m","max_tokens":1,"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"web_search_20250305","name":"web_search"}]}`,
		},
		{
			protocol: ProtocolAnthropicMessages,
			body:     `{"model":"m","max_tokens":1,"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"computer_20250124","name":"computer"}]}`,
		},
		{
			protocol: ProtocolAnthropicMessages,
			body:     `{"model":"m","max_tokens":1,"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"code_execution_20250522","name":"code_execution"}]}`,
		},
	}
	for _, test := range cases {
		t.Run(string(test.protocol)+"/"+test.body, func(t *testing.T) {
			if _, err := DecodeRequest(test.protocol, []byte(test.body)); !errors.Is(err, ErrUnsupportedCapability) {
				t.Fatalf("accepted hosted tool request: %v", err)
			}
		})
	}
}
