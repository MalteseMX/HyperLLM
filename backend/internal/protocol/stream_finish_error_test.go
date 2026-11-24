package protocol

import (
	"errors"
	"strings"
	"testing"
)

func TestStreamWritersRejectUnstructuredFinishError(t *testing.T) {
	for _, target := range allProtocols {
		t.Run(string(target), func(t *testing.T) {
			writer, err := NewStreamWriter(target, StreamWriteContext{Model: "m"})
			if err != nil {
				t.Fatal(err)
			}
			started, err := writer.WriteEvent(StreamEvent{Kind: EventResponseStart, ResponseID: "resp_1"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(started) == 0 {
				t.Fatal("writer did not emit the response start")
			}

			written, err := writer.WriteEvent(StreamEvent{
				Kind:         EventResponseCompleted,
				FinishReason: FinishError,
			}, started)
			if !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("expected protocol error, got %v", err)
			}
			if len(written) != 0 {
				t.Fatalf("writer emitted a successful terminal event after FinishError: %s", written)
			}
		})
	}
}

func TestAnthropicNativeUnknownStopReasonStreamIsPreserved(t *testing.T) {
	completion := StreamEvent{
		Kind:                EventResponseCompleted,
		FinishReason:        FinishError,
		AnthropicStopReason: "future_reason",
	}

	writer, err := NewStreamWriter(ProtocolAnthropicMessages, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	output, err := writer.WriteEvent(StreamEvent{Kind: EventResponseStart, ResponseID: "msg_1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	output, err = writer.WriteEvent(completion, output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), `"stop_reason":"future_reason"`) || !strings.Contains(string(output), `event: message_stop`) {
		t.Fatalf("Anthropic native stop reason was not preserved: %s", output)
	}

	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		writer, err := NewStreamWriter(target, StreamWriteContext{Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.WriteEvent(completion, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently accepted an unrepresentable native stop reason: %v", target, err)
		}
	}
}

func TestStreamWritersRejectInconsistentAnthropicStopReason(t *testing.T) {
	completion := StreamEvent{
		Kind:                EventResponseCompleted,
		FinishReason:        FinishError,
		AnthropicStopReason: "end_turn",
	}
	for _, target := range allProtocols {
		t.Run(string(target), func(t *testing.T) {
			writer, err := NewStreamWriter(target, StreamWriteContext{Model: "m"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := writer.WriteEvent(completion, nil); !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("accepted inconsistent finish reason and native stop reason: %v", err)
			}
		})
	}
}
