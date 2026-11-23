package protocol

import (
	"errors"
	"testing"
)

func TestChatFinishReasonsDecodeDocumentedValues(t *testing.T) {
	tests := []struct {
		wire string
		want FinishReason
	}{
		{wire: "stop", want: FinishStop},
		{wire: "length", want: FinishLength},
		{wire: "tool_calls", want: FinishToolCalls},
		{wire: "function_call", want: FinishToolCalls},
		{wire: "content_filter", want: FinishContentFilter},
	}

	for _, test := range tests {
		t.Run(test.wire, func(t *testing.T) {
			got, err := parseChatFinishReason(test.wire)
			if err != nil || got != test.want {
				t.Fatalf("finish reason %q mapped to %q, err=%v, want %q", test.wire, got, err, test.want)
			}
		})
	}
}

func TestChatSyncResponseRejectsUnknownOrMissingFinishReason(t *testing.T) {
	for _, body := range []string{
		`{"id":"c","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"future_reason"}]}`,
		`{"id":"c","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":null}]}`,
		`{"id":"c","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"ok"}}]}`,
	} {
		if _, err := DecodeResponse(ProtocolOpenAIChat, []byte(body)); !errors.Is(err, ErrProtocolViolation) {
			t.Fatalf("accepted invalid finish reason in %s, err=%v", body, err)
		}
	}
}

func TestChatStreamRejectsUnknownFinishReason(t *testing.T) {
	reader, err := NewStreamReader(ProtocolOpenAIChat)
	if err != nil {
		t.Fatal(err)
	}
	frame := AppendSSEDataFrame(nil, []byte(`{"id":"c","model":"m","choices":[{"index":0,"delta":{},"finish_reason":"future_reason"}]}`))
	if err := reader.Feed(frame, func(StreamEvent) error { return nil }); !errors.Is(err, ErrProtocolViolation) {
		t.Fatalf("accepted unknown streaming finish reason, err=%v", err)
	}
}

func FuzzChatFinishReasonMapping(f *testing.F) {
	for _, reason := range []string{"stop", "length", "tool_calls", "function_call", "content_filter", "future_reason", ""} {
		f.Add(reason)
	}
	f.Fuzz(func(t *testing.T, reason string) {
		mapped, err := parseChatFinishReason(reason)
		switch reason {
		case "stop":
			if err != nil || mapped != FinishStop {
				t.Fatalf("stop mapped to %q, err=%v", mapped, err)
			}
		case "length":
			if err != nil || mapped != FinishLength {
				t.Fatalf("length mapped to %q, err=%v", mapped, err)
			}
		case "tool_calls", "function_call":
			if err != nil || mapped != FinishToolCalls {
				t.Fatalf("tool reason mapped to %q, err=%v", mapped, err)
			}
		case "content_filter":
			if err != nil || mapped != FinishContentFilter {
				t.Fatalf("content_filter mapped to %q, err=%v", mapped, err)
			}
		default:
			if !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("accepted unknown finish reason %q, err=%v", reason, err)
			}
		}
	})
}
