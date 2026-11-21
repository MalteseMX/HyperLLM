package protocol

import (
	"errors"
	"testing"
)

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

func TestStreamReadersRequireExplicitTerminal(t *testing.T) {
	for _, p := range allProtocols {
		t.Run(string(p), func(t *testing.T) {
			wire := completionStreamFixture(p)
			for _, cut := range []int{0, 1, len(wire) / 2, len(wire) - 1, len(wire)} {
				reader, err := NewStreamReader(p)
				if err != nil {
					t.Fatal(err)
				}
				completed := 0
				emit := func(ev StreamEvent) error {
					if ev.Kind == EventResponseCompleted {
						completed++
					}
					return nil
				}
				if err := reader.Feed(wire[:cut], emit); err != nil {
					t.Fatal(err)
				}
				err = reader.Finish(emit)
				if cut < len(wire) {
					if !errors.Is(err, ErrProtocolViolation) || completed != 0 {
						t.Fatalf("cut=%d completion=%d err=%v", cut, completed, err)
					}
				} else if err != nil || completed != 1 {
					t.Fatalf("full stream completion=%d err=%v", completed, err)
				}
			}
		})
	}
}

func TestStreamReadersRejectEventsAfterTerminal(t *testing.T) {
	for _, p := range allProtocols {
		t.Run(string(p), func(t *testing.T) {
			reader, err := NewStreamReader(p)
			if err != nil {
				t.Fatal(err)
			}
			emit := func(StreamEvent) error { return nil }
			wire := completionStreamFixture(p)
			if err := reader.Feed(wire, emit); err != nil {
				t.Fatal(err)
			}
			if err := reader.Finish(emit); err != nil {
				t.Fatal(err)
			}
			if err := reader.Feed(wire, emit); !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("expected event after terminal error, got %v", err)
			}
		})
	}
}

func TestChatUsageWaitsForDone(t *testing.T) {
	reader, err := NewStreamReader(ProtocolOpenAIChat)
	if err != nil {
		t.Fatal(err)
	}
	wire := AppendSSEDataFrame(nil, []byte(`{"id":"c","model":"m","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":"stop"}]}`))
	wire = AppendSSEDataFrame(wire, []byte(`{"id":"c","model":"m","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	completed, usage := 0, 0
	emit := func(ev StreamEvent) error {
		switch ev.Kind {
		case EventResponseCompleted:
			completed++
		case EventUsage:
			usage++
		}
		return nil
	}
	if err := reader.Feed(wire, emit); err != nil {
		t.Fatal(err)
	}
	if completed != 0 || usage != 1 {
		t.Fatalf("before DONE completion=%d usage=%d", completed, usage)
	}
	if err := reader.Feed(FrameOpenAIDone, emit); err != nil {
		t.Fatal(err)
	}
	if err := reader.Finish(emit); err != nil || completed != 1 {
		t.Fatalf("after DONE completion=%d err=%v", completed, err)
	}
}

func TestChatDoneRequiresFinishReason(t *testing.T) {
	reader, err := NewStreamReader(ProtocolOpenAIChat)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Feed(FrameOpenAIDone, func(StreamEvent) error { return nil }); !errors.Is(err, ErrProtocolViolation) {
		t.Fatalf("expected missing finish_reason error, got %v", err)
	}
}

func FuzzStreamTerminalChunkBoundaries(f *testing.F) {
	f.Add(uint8(0), uint16(0), uint8(1))
	f.Add(uint8(1), uint16(65535), uint8(2))
	f.Add(uint8(2), uint16(100), uint8(7))
	f.Fuzz(func(t *testing.T, protocolIndex uint8, cutoff uint16, chunkSize uint8) {
		p := allProtocols[int(protocolIndex)%len(allProtocols)]
		wire := completionStreamFixture(p)
		cut := int(cutoff) % (len(wire) + 1)
		wire = wire[:cut]
		reader, err := NewStreamReader(p)
		if err != nil {
			t.Fatal(err)
		}
		completed := 0
		emit := func(ev StreamEvent) error {
			if ev.Kind == EventResponseCompleted {
				completed++
			}
			return nil
		}
		step := int(chunkSize) + 1
		for offset := 0; offset < len(wire); offset += step {
			if err := reader.Feed(wire[offset:min(offset+step, len(wire))], emit); err != nil {
				t.Fatal(err)
			}
		}
		err = reader.Finish(emit)
		if cut == len(completionStreamFixture(p)) {
			if err != nil || completed != 1 {
				t.Fatalf("full stream completed=%d err=%v", completed, err)
			}
		} else if !errors.Is(err, ErrProtocolViolation) || completed != 0 {
			t.Fatalf("truncated stream completed=%d err=%v", completed, err)
		}
	})
}
