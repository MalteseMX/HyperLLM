package protocol

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func TestProtocolCacheWriteUsageDetailsRoundTrip(t *testing.T) {
	fixtures := map[Protocol][]byte{
		ProtocolOpenAIChat:        []byte(`{"id":"chat_1","object":"chat.completion","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12,"prompt_tokens_details":{"cached_tokens":3,"cache_write_tokens":4},"completion_tokens_details":{"reasoning_tokens":1}}}`),
		ProtocolOpenAIResponses:   []byte(`{"id":"resp_1","object":"response","model":"m","status":"completed","output":[{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":10,"output_tokens":2,"total_tokens":12,"input_tokens_details":{"cached_tokens":3,"cache_write_tokens":4,"cache_write_tokens_details":{"ttl_30m_tokens":1,"ttl_12h_tokens":3}},"output_tokens_details":{"reasoning_tokens":1}}}`),
		ProtocolAnthropicMessages: []byte(`{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":2,"cache_read_input_tokens":3,"cache_creation_input_tokens":4,"cache_creation":{"ephemeral_5m_input_tokens":1,"ephemeral_1h_input_tokens":3},"output_tokens_details":{"thinking_tokens":1}}}`),
	}

	for _, source := range allProtocols {
		t.Run(string(source), func(t *testing.T) {
			response, err := DecodeResponse(source, fixtures[source])
			if err != nil {
				t.Fatal(err)
			}
			expectedInputTokens := uint64(3)
			if source == ProtocolAnthropicMessages {
				expectedInputTokens = 10
			}
			if response.Usage == nil || response.Usage.InputTokens != expectedInputTokens || response.Usage.CacheReadTokens != 3 ||
				response.Usage.CacheWriteTokens != 4 || response.Usage.OutputTokens != 2 || response.Usage.ReasoningTokens != 1 {
				t.Fatalf("usage fields were not mapped into the IR: %+v", response.Usage)
			}

			wire, err := EncodeResponse(source, response, nil)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodeResponse(source, wire)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Usage == nil || decoded.Usage.CacheWriteTokens != 4 || decoded.Usage.ReasoningTokens != 1 {
				t.Fatalf("usage fields changed after same-protocol round trip: %+v", decoded.Usage)
			}

			switch source {
			case ProtocolOpenAIChat:
				if !strings.Contains(string(wire), `"cache_write_tokens":4`) {
					t.Fatalf("Chat cache-write count missing from output: %s", wire)
				}
			case ProtocolOpenAIResponses:
				if decoded.Usage.CacheWriteBreakdown == nil || decoded.Usage.CacheWriteBreakdown.Protocol != source ||
					decoded.Usage.CacheWriteBreakdown.ShortTTLTokens != 1 || decoded.Usage.CacheWriteBreakdown.LongTTLTokens != 3 {
					t.Fatalf("Responses cache-write retention details changed: %+v", decoded.Usage.CacheWriteBreakdown)
				}
				if !strings.Contains(string(wire), `"ttl_30m_tokens":1`) || !strings.Contains(string(wire), `"ttl_12h_tokens":3`) {
					t.Fatalf("Responses cache-write retention details missing from output: %s", wire)
				}
			case ProtocolAnthropicMessages:
				if decoded.Usage.CacheWriteBreakdown == nil || decoded.Usage.CacheWriteBreakdown.Protocol != source ||
					decoded.Usage.CacheWriteBreakdown.ShortTTLTokens != 1 || decoded.Usage.CacheWriteBreakdown.LongTTLTokens != 3 {
					t.Fatalf("Anthropic cache-write retention details changed: %+v", decoded.Usage.CacheWriteBreakdown)
				}
				if !strings.Contains(string(wire), `"ephemeral_5m_input_tokens":1`) || !strings.Contains(string(wire), `"ephemeral_1h_input_tokens":3`) ||
					!strings.Contains(string(wire), `"thinking_tokens":1`) {
					t.Fatalf("Anthropic usage details missing from output: %s", wire)
				}
			}

			if source != ProtocolOpenAIChat {
				for _, target := range allProtocols {
					if target == source {
						continue
					}
					if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrUnsupportedCapability) {
						t.Fatalf("%s cache-write retention details silently crossed into %s, err=%v", source, target, err)
					}
				}
			}
		})
	}
}

func TestStreamWritersPreserveProtocolCacheWriteUsage(t *testing.T) {
	usageByProtocol := map[Protocol]Usage{
		ProtocolOpenAIChat: {
			InputTokens: 3, OutputTokens: 4, CacheReadTokens: 2, CacheWriteTokens: 1, ReasoningTokens: 2,
		},
		ProtocolOpenAIResponses: {
			InputTokens: 3, OutputTokens: 4, CacheReadTokens: 2, CacheWriteTokens: 4, ReasoningTokens: 2,
			CacheWriteBreakdown: &CacheWriteBreakdown{Protocol: ProtocolOpenAIResponses, ShortTTLTokens: 1, LongTTLTokens: 3},
		},
		ProtocolAnthropicMessages: {
			InputTokens: 3, OutputTokens: 4, CacheReadTokens: 2, CacheWriteTokens: 4, ReasoningTokens: 2,
			CacheWriteBreakdown: &CacheWriteBreakdown{Protocol: ProtocolAnthropicMessages, ShortTTLTokens: 1, LongTTLTokens: 3},
		},
	}

	for _, protocol := range allProtocols {
		t.Run(string(protocol), func(t *testing.T) {
			writer, err := NewStreamWriter(protocol, StreamWriteContext{Model: "m", IncludeUsage: true})
			if err != nil {
				t.Fatal(err)
			}
			usage := usageByProtocol[protocol]
			events := []StreamEvent{
				{Kind: EventResponseStart, ResponseID: "r_1", Model: "m"},
				{Kind: EventContentBlockStart, BlockIndex: 0, BlockType: ContentText},
				{Kind: EventContentBlockDelta, BlockIndex: 0, BlockType: ContentText, TextDelta: "ok"},
				{Kind: EventContentBlockStop, BlockIndex: 0, BlockType: ContentText},
				{Kind: EventUsage, Usage: &usage},
				{Kind: EventResponseCompleted, FinishReason: FinishStop},
			}
			var wire []byte
			for _, event := range events {
				wire, err = writer.WriteEvent(event, wire)
				if err != nil {
					t.Fatal(err)
				}
			}

			reader, err := NewStreamReader(protocol)
			if err != nil {
				t.Fatal(err)
			}
			var got *Usage
			emit := func(event StreamEvent) error {
				if event.Kind == EventUsage {
					copy := *event.Usage
					got = &copy
				}
				return nil
			}
			if err := reader.Feed(wire, emit); err != nil {
				t.Fatal(err)
			}
			if err := reader.Finish(emit); err != nil {
				t.Fatal(err)
			}
			if got == nil || got.CacheWriteTokens != usage.CacheWriteTokens || got.ReasoningTokens != usage.ReasoningTokens {
				t.Fatalf("stream usage fields changed: got=%+v want=%+v", got, usage)
			}
			if usage.CacheWriteBreakdown != nil && (got.CacheWriteBreakdown == nil ||
				got.CacheWriteBreakdown.ShortTTLTokens != usage.CacheWriteBreakdown.ShortTTLTokens ||
				got.CacheWriteBreakdown.LongTTLTokens != usage.CacheWriteBreakdown.LongTTLTokens) {
				t.Fatalf("stream cache-write retention details changed: got=%+v want=%+v", got.CacheWriteBreakdown, usage.CacheWriteBreakdown)
			}
		})
	}
}

func TestProtocolUsageRejectsInconsistentCacheWriteDetails(t *testing.T) {
	tests := []struct {
		name   string
		decode func(*jsonx.Cursor) (Usage, error)
		usage  string
	}{
		{
			name:   "openai chat",
			decode: decodeOpenAIChatUsage,
			usage:  `{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7,"prompt_tokens_details":{"cached_tokens":4,"cache_write_tokens":2}}`,
		},
		{
			name:   "openai responses",
			decode: decodeResponsesUsage,
			usage:  `{"input_tokens":10,"output_tokens":2,"total_tokens":12,"input_tokens_details":{"cache_write_tokens":3,"cache_write_tokens_details":{"ttl_30m_tokens":1,"ttl_12h_tokens":1}}}`,
		},
		{
			name:   "anthropic messages",
			decode: decodeAnthropicUsage,
			usage:  `{"input_tokens":10,"output_tokens":2,"cache_creation_input_tokens":3,"cache_creation":{"ephemeral_5m_input_tokens":1,"ephemeral_1h_input_tokens":1}}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cur := jsonx.NewCursor([]byte(test.usage))
			if _, err := test.decode(&cur); !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("accepted inconsistent cache-write usage, err=%v", err)
			}
		})
	}
}

func TestOpenAIResponsesUsageIncludesRequiredZeroValueDetails(t *testing.T) {
	wire := appendOpenAIResponsesUsage(nil, Usage{})
	for _, field := range []string{
		`"input_tokens_details":{"cached_tokens":0,"cache_write_tokens":0}`,
		`"output_tokens_details":{"reasoning_tokens":0}`,
	} {
		if !strings.Contains(string(wire), field) {
			t.Fatalf("Responses usage omitted required zero-value detail %s: %s", field, wire)
		}
	}
}

func TestOpenAIUsageRequiresConsistentTotalTokens(t *testing.T) {
	tests := []struct {
		name   string
		decode func(*jsonx.Cursor) (Usage, error)
		usage  string
		valid  bool
	}{
		{name: "chat valid", decode: decodeOpenAIChatUsage, usage: `{"prompt_tokens":4,"completion_tokens":3,"total_tokens":7}`, valid: true},
		{name: "chat missing total", decode: decodeOpenAIChatUsage, usage: `{"prompt_tokens":4,"completion_tokens":3}`},
		{name: "chat missing prompt", decode: decodeOpenAIChatUsage, usage: `{"completion_tokens":3,"total_tokens":7}`},
		{name: "chat inconsistent total", decode: decodeOpenAIChatUsage, usage: `{"prompt_tokens":4,"completion_tokens":3,"total_tokens":8}`},
		{name: "responses valid", decode: decodeResponsesUsage, usage: `{"input_tokens":4,"output_tokens":3,"total_tokens":7}`, valid: true},
		{name: "responses missing total", decode: decodeResponsesUsage, usage: `{"input_tokens":4,"output_tokens":3}`},
		{name: "responses missing output", decode: decodeResponsesUsage, usage: `{"input_tokens":4,"total_tokens":7}`},
		{name: "responses inconsistent total", decode: decodeResponsesUsage, usage: `{"input_tokens":4,"output_tokens":3,"total_tokens":8}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cur := jsonx.NewCursor([]byte(test.usage))
			_, err := test.decode(&cur)
			if test.valid && err != nil {
				t.Fatalf("valid usage was rejected: %v", err)
			}
			if !test.valid && !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("expected invalid usage protocol error, got %v", err)
			}
		})
	}
}

func TestOpenAIUsageTotalsAreValidatedForSyncAndSSE(t *testing.T) {
	tests := []struct {
		name     string
		protocol Protocol
		body     []byte
		stream   []byte
	}{
		{
			name:     "chat",
			protocol: ProtocolOpenAIChat,
			body:     []byte(`{"id":"c","model":"m","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":3}}`),
			stream:   AppendSSEDataFrame(nil, []byte(`{"id":"c","model":"m","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":3}}`)),
		},
		{
			name:     "responses",
			protocol: ProtocolOpenAIResponses,
			body:     []byte(`{"id":"r","model":"m","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":3}}`),
			stream:   AppendSSENamedFrame(nil, "response.completed", []byte(`{"type":"response.completed","response":{"id":"r","usage":{"input_tokens":1,"output_tokens":1,"total_tokens":3}}}`)),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := DecodeResponse(test.protocol, test.body); !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("sync decoder accepted inconsistent total_tokens, err=%v", err)
			}
			reader, err := NewStreamReader(test.protocol)
			if err != nil {
				t.Fatal(err)
			}
			if err := reader.Feed(test.stream, func(StreamEvent) error { return nil }); !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("stream decoder accepted inconsistent total_tokens, err=%v", err)
			}
		})
	}
}

func FuzzCacheWriteUsageDetailsRoundTrip(f *testing.F) {
	f.Add(uint8(0), uint16(1), uint16(3))
	f.Add(uint8(1), uint16(0), uint16(0))
	f.Add(uint8(1), uint16(100), uint16(250))
	f.Fuzz(func(t *testing.T, protocolSelector uint8, shortTokens, longTokens uint16) {
		protocol := ProtocolOpenAIResponses
		if protocolSelector%2 == 0 {
			protocol = ProtocolAnthropicMessages
		}
		usage := Usage{
			InputTokens:      7,
			OutputTokens:     11,
			CacheReadTokens:  5,
			CacheWriteTokens: uint64(shortTokens) + uint64(longTokens),
			ReasoningTokens:  2,
			CacheWriteBreakdown: &CacheWriteBreakdown{
				Protocol:       protocol,
				ShortTTLTokens: uint64(shortTokens),
				LongTTLTokens:  uint64(longTokens),
			},
		}
		response := &Response{
			ID: "r_1", Model: "m", FinishReason: FinishStop,
			Message: Message{Role: RoleAssistant, Content: []ContentBlock{{Type: ContentText, Text: RawTextFromString("ok")}}},
			Usage:   &usage,
		}
		wire, err := EncodeResponse(protocol, response, nil)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeResponse(protocol, wire)
		if err != nil {
			t.Fatal(err)
		}
		if decoded.Usage == nil || decoded.Usage.CacheWriteTokens != usage.CacheWriteTokens ||
			decoded.Usage.CacheWriteBreakdown == nil ||
			decoded.Usage.CacheWriteBreakdown.ShortTTLTokens != uint64(shortTokens) ||
			decoded.Usage.CacheWriteBreakdown.LongTTLTokens != uint64(longTokens) {
			t.Fatalf("cache-write usage changed after round trip: got=%+v want=%+v", decoded.Usage, usage)
		}
	})
}

func FuzzOpenAIUsageTotalConsistency(f *testing.F) {
	f.Add(uint8(0), uint16(4), uint16(3), uint16(7))
	f.Add(uint8(1), uint16(1), uint16(2), uint16(9))
	f.Add(uint8(1), uint16(0), uint16(0), uint16(0))
	f.Fuzz(func(t *testing.T, protocolSelector uint8, inputTokens, outputTokens, totalTokens uint16) {
		protocol := ProtocolOpenAIChat
		usage := fmt.Sprintf(`{"prompt_tokens":%d,"completion_tokens":%d,"total_tokens":%d}`, inputTokens, outputTokens, totalTokens)
		if protocolSelector%2 == 1 {
			protocol = ProtocolOpenAIResponses
			usage = fmt.Sprintf(`{"input_tokens":%d,"output_tokens":%d,"total_tokens":%d}`, inputTokens, outputTokens, totalTokens)
		}
		cur := jsonx.NewCursor([]byte(usage))
		var err error
		if protocol == ProtocolOpenAIChat {
			_, err = decodeOpenAIChatUsage(&cur)
		} else {
			_, err = decodeResponsesUsage(&cur)
		}
		wantValid := uint32(inputTokens)+uint32(outputTokens) == uint32(totalTokens)
		if (err == nil) != wantValid {
			t.Fatalf("total validation mismatch for %s usage %s: err=%v", protocol, usage, err)
		}
	})
}
