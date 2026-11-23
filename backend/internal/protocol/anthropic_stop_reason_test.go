package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAnthropicStopMetadataRoundTripAndOpenAIRejection(t *testing.T) {
	body := []byte(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-model","content":[{"type":"text","text":"done"}],"stop_reason":"stop_sequence","stop_sequence":"<END>","stop_details":{"type":"stop_sequence"},"usage":{"input_tokens":2,"output_tokens":3}}`)
	response, err := DecodeResponse(ProtocolAnthropicMessages, body)
	if err != nil {
		t.Fatal(err)
	}
	if response.FinishReason != FinishStop || response.AnthropicStopReason != "stop_sequence" || response.AnthropicStopSequence == nil || *response.AnthropicStopSequence != "<END>" {
		t.Fatalf("stop metadata decoded incorrectly: %#v", response)
	}
	wire, err := EncodeResponse(ProtocolAnthropicMessages, response, nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeResponse(ProtocolAnthropicMessages, wire)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.AnthropicStopReason != response.AnthropicStopReason || decoded.AnthropicStopSequence == nil || *decoded.AnthropicStopSequence != *response.AnthropicStopSequence || !bytes.Equal(decoded.AnthropicStopDetails, response.AnthropicStopDetails) {
		t.Fatalf("stop metadata changed after round trip: %s", wire)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped Anthropic stop metadata, err=%v", target, err)
		}
	}
}

func TestAnthropicStopReasonsPreserveNativeSemantics(t *testing.T) {
	for _, reason := range []string{"pause_turn", "server_timeout", "compaction", "schema_enforcement_failed", "future_reason"} {
		t.Run(reason, func(t *testing.T) {
			body := []byte(`{"id":"msg_1","model":"m","content":[],"stop_reason":` + string(jsonString(reason)) + `,"stop_sequence":null,"stop_details":null}`)
			response, err := DecodeResponse(ProtocolAnthropicMessages, body)
			if err != nil {
				t.Fatal(err)
			}
			wire, err := EncodeResponse(ProtocolAnthropicMessages, response, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(wire, []byte(`"stop_reason":`+string(jsonString(reason)))) {
				t.Fatalf("native stop reason was rewritten: %s", wire)
			}
			if _, err := EncodeResponse(ProtocolOpenAIChat, response, nil); !errors.Is(err, ErrUnsupportedCapability) {
				t.Fatalf("unrepresentable reason %q was accepted, err=%v", reason, err)
			}
		})
	}
}

func TestAnthropicContextWindowStopIsNotCollapsedToOpenAILength(t *testing.T) {
	body := []byte(`{"id":"msg_1","model":"m","content":[],"stop_reason":"model_context_window_exceeded","stop_sequence":null}`)
	response, err := DecodeResponse(ProtocolAnthropicMessages, body)
	if err != nil {
		t.Fatal(err)
	}
	if response.FinishReason != FinishLength {
		t.Fatalf("context-window stop mapped to %q", response.FinishReason)
	}
	if _, err := EncodeResponse(ProtocolOpenAIChat, response, nil); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("context-window exhaustion was collapsed to output length, err=%v", err)
	}
}

func TestAnthropicStopSequenceRequiresMatchingReason(t *testing.T) {
	for _, body := range []string{
		`{"id":"msg_1","model":"m","content":[]}`,
		`{"id":"msg_1","model":"m","content":[],"stop_reason":"stop_sequence","stop_sequence":null}`,
		`{"id":"msg_1","model":"m","content":[],"stop_reason":"end_turn","stop_sequence":"<END>"}`,
		`{"id":"msg_1","model":"m","content":[],"stop_reason":"end_turn","stop_details":[]}`,
	} {
		if _, err := DecodeResponse(ProtocolAnthropicMessages, []byte(body)); !errors.Is(err, ErrProtocolViolation) {
			t.Fatalf("accepted invalid stop metadata %s, err=%v", body, err)
		}
	}
}

func TestAnthropicStopMetadataRoundTripsThroughSSE(t *testing.T) {
	wire := AppendSSENamedFrame(nil, "message_start", []byte(`{"type":"message_start","message":{"id":"msg_1","model":"m","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`))
	wire = AppendSSENamedFrame(wire, "message_delta", []byte(`{"type":"message_delta","delta":{"stop_reason":"stop_sequence","stop_sequence":"<END>","stop_details":{"type":"stop_sequence"}},"usage":{"output_tokens":1}}`))
	wire = AppendSSENamedFrame(wire, "message_stop", []byte(`{"type":"message_stop"}`))
	reader, err := NewStreamReader(ProtocolAnthropicMessages)
	if err != nil {
		t.Fatal(err)
	}
	var completion *StreamEvent
	emit := func(event StreamEvent) error {
		if event.Kind == EventResponseCompleted {
			copy := event
			completion = &copy
		}
		return nil
	}
	if err := reader.Feed(wire, emit); err != nil {
		t.Fatal(err)
	}
	if err := reader.Finish(emit); err != nil {
		t.Fatal(err)
	}
	if completion == nil || completion.AnthropicStopReason != "stop_sequence" || completion.AnthropicStopSequence == nil || *completion.AnthropicStopSequence != "<END>" || !bytes.Equal(completion.AnthropicStopDetails, []byte(`{"type":"stop_sequence"}`)) {
		t.Fatalf("stream stop metadata was lost: %#v", completion)
	}
	writer, err := NewStreamWriter(ProtocolAnthropicMessages, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	output, err := writer.WriteEvent(*completion, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), `"stop_reason":"stop_sequence","stop_sequence":"<END>","stop_details":{"type":"stop_sequence"}`) {
		t.Fatalf("stream stop metadata changed after round trip: %s", output)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		writer, err := NewStreamWriter(target, StreamWriteContext{Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.WriteEvent(*completion, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped stop_sequence, err=%v", target, err)
		}
	}
}

func FuzzAnthropicStopMetadataRoundTrip(f *testing.F) {
	f.Add("pause_turn", "", "detail", uint8(0))
	f.Add("stop_sequence", "<END>", "metadata", uint8(1))
	f.Add("future_reason", "", "", uint8(2))
	f.Fuzz(func(t *testing.T, reason, sequence, details string, variant uint8) {
		reason = strings.ToValidUTF8(reason, "\uFFFD")
		sequence = strings.ToValidUTF8(sequence, "\uFFFD")
		if reason == "" {
			reason = "end_turn"
		}
		reasonJSON, err := json.Marshal(reason)
		if err != nil {
			t.Fatal(err)
		}
		sequenceJSON := []byte("null")
		if reason == "stop_sequence" {
			sequenceJSON, err = json.Marshal(sequence)
			if err != nil {
				t.Fatal(err)
			}
		}
		detailsJSON, err := json.Marshal(map[string]string{"detail": details, "variant": string(rune('a' + variant%26))})
		if err != nil {
			t.Fatal(err)
		}
		fields := []string{
			`"stop_reason":` + string(reasonJSON),
			`"stop_sequence":` + string(sequenceJSON),
			`"stop_details":` + string(detailsJSON),
		}
		if variant%2 == 1 {
			fields[0], fields[2] = fields[2], fields[0]
		}
		body := []byte(`{"id":"msg_1","model":"m","content":[],` + strings.Join(fields, ",") + `}`)
		response, err := DecodeResponse(ProtocolAnthropicMessages, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeResponse(ProtocolAnthropicMessages, response, nil)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeResponse(ProtocolAnthropicMessages, wire)
		if err != nil {
			t.Fatal(err)
		}
		if decoded.AnthropicStopReason != reason || !bytes.Equal(decoded.AnthropicStopDetails, response.AnthropicStopDetails) || (decoded.AnthropicStopSequence == nil) != (response.AnthropicStopSequence == nil) {
			t.Fatalf("stop metadata changed after fuzz round trip: %s", wire)
		}
		if decoded.AnthropicStopSequence != nil && *decoded.AnthropicStopSequence != *response.AnthropicStopSequence {
			t.Fatalf("stop sequence changed after fuzz round trip: %s", wire)
		}
	})
}

func jsonString(value string) []byte {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return encoded
}
