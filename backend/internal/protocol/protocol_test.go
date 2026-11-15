package protocol

import "testing"

func TestProtocolPathsAvoidDoubleVersionPrefix(t *testing.T) {
	cases := []struct {
		protocol     Protocol
		inboundPath  string
		upstreamPath string
	}{
		{ProtocolOpenAIChat, "/v1/chat/completions", "/chat/completions"},
		{ProtocolOpenAIResponses, "/v1/responses", "/responses"},
		{ProtocolAnthropicMessages, "/v1/messages", "/messages"},
	}
	for _, tc := range cases {
		if got := tc.protocol.InboundPath(); got != tc.inboundPath {
			t.Fatalf("%s InboundPath() = %q, want %q", tc.protocol, got, tc.inboundPath)
		}
		if got := tc.protocol.UpstreamPath(); got != tc.upstreamPath {
			t.Fatalf("%s UpstreamPath() = %q, want %q", tc.protocol, got, tc.upstreamPath)
		}
	}
}
