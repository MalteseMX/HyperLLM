package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"unicode/utf8"
)

func TestAnthropicRedactedThinkingRoundTrips(t *testing.T) {
	missingData := []byte(`{"model":"m","max_tokens":1,"messages":[{"role":"assistant","content":[{"type":"redacted_thinking"}]}]}`)
	if _, err := DecodeRequest(ProtocolAnthropicMessages, missingData); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("redacted_thinking without data accepted, err=%v", err)
	}
	data := "opaque\\/密文\nvalue"
	encodedData, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	requestBody := []byte(`{"model":"m","max_tokens":1,"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":` + string(encodedData) + `}]},{"role":"user","content":"continue"}]}`)
	request, err := DecodeRequest(ProtocolAnthropicMessages, requestBody)
	if err != nil {
		t.Fatal(err)
	}
	block := request.Messages[0].Content[0]
	if block.Type != ContentThinking || !block.Replay.Redacted || block.Replay.RedactedData != data {
		t.Fatalf("redacted thinking decode = %+v", block)
	}
	requestWire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(requestWire, encodedData) {
		t.Fatalf("Anthropic request did not preserve opaque data: %s", requestWire)
	}
	for _, protocol := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeRequest(protocol, request, nil); !errors.Is(err, ErrUnsupportedCapability) && !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("%s request accepted redacted thinking, err=%v", protocol, err)
		}
	}

	responseBody := []byte(`{"id":"r","type":"message","role":"assistant","model":"m","content":[{"type":"redacted_thinking","data":` + string(encodedData) + `}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`)
	response, err := DecodeResponse(ProtocolAnthropicMessages, responseBody)
	if err != nil {
		t.Fatal(err)
	}
	responseWire, err := EncodeResponse(ProtocolAnthropicMessages, response, nil)
	if err != nil || !bytes.Contains(responseWire, encodedData) {
		t.Fatalf("Anthropic response replay err=%v body=%s", err, responseWire)
	}
	for _, protocol := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeResponse(protocol, response, nil); !errors.Is(err, ErrInvalidRequest) && !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s response accepted Anthropic thinking replay, err=%v", protocol, err)
		}
	}
}

func TestAnthropicStreamPreservesRedactedThinkingStart(t *testing.T) {
	data := `opaque "signed" payload`
	encodedData, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	wire := AppendSSENamedFrame(nil, "message_start", []byte(`{"type":"message_start","message":{"id":"msg_1","model":"m","content":[],"usage":{"input_tokens":0,"output_tokens":0}}}`))
	wire = AppendSSENamedFrame(wire, "content_block_start", []byte(`{"type":"content_block_start","index":0,"content_block":{"type":"redacted_thinking","data":`+string(encodedData)+`}}`))
	wire = AppendSSENamedFrame(wire, "content_block_stop", []byte(`{"type":"content_block_stop","index":0}`))
	wire = AppendSSENamedFrame(wire, "message_delta", []byte(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`))
	wire = AppendSSENamedFrame(wire, "message_stop", []byte(`{"type":"message_stop"}`))

	reader, err := NewStreamReader(ProtocolAnthropicMessages)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := reader.Feed(wire, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reader.Finish(func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	writer, err := NewStreamWriter(ProtocolAnthropicMessages, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	var replayed []byte
	for _, event := range events {
		replayed, err = writer.WriteEvent(event, replayed)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Contains(replayed, encodedData) {
		t.Fatalf("stream writer lost redacted thinking data: %s", replayed)
	}
	reader, err = NewStreamReader(ProtocolAnthropicMessages)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	if err := reader.Feed(replayed, func(event StreamEvent) error {
		if event.Kind == EventContentBlockStart && event.Replay.Redacted {
			seen = event.Replay.RedactedData == data
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reader.Finish(func(StreamEvent) error { return nil }); err != nil || !seen {
		t.Fatalf("redacted replay seen=%t err=%v", seen, err)
	}
}

func TestThinkingReplayCannotCrossOpenAIChatStream(t *testing.T) {
	writer, err := NewStreamWriter(ProtocolOpenAIChat, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []StreamEvent{
		{Kind: EventContentBlockStart, BlockIndex: 0, BlockType: ContentThinking, Replay: ThinkingReplay{Source: ThinkingSourceAnthropic}},
		{Kind: EventContentBlockDelta, BlockIndex: 0, BlockType: ContentThinking, Thinking: "secret"},
		{Kind: EventThinkingSignatureDelta, BlockIndex: 0, Signature: "sig"},
		{Kind: EventThinkingBlockCompleted, BlockIndex: 0, Replay: ThinkingReplay{Source: ThinkingSourceAnthropic, Signature: "sig"}},
	} {
		if _, err := writer.WriteEvent(event, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("Chat stream accepted thinking event %+v, err=%v", event, err)
		}
	}

	responsesWriter, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := responsesWriter.WriteEvent(StreamEvent{
		Kind: EventContentBlockStart, BlockIndex: 0, BlockType: ContentThinking,
		Replay: ThinkingReplay{Source: ThinkingSourceAnthropic, Redacted: true, RedactedData: "opaque"},
	}, nil); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("Responses stream accepted Anthropic replay, err=%v", err)
	}

	converseWriter, err := NewStreamWriter(ProtocolAnthropicMessages, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := converseWriter.WriteEvent(StreamEvent{
		Kind: EventContentBlockStart, BlockIndex: 0, BlockType: ContentThinking,
		Replay: ThinkingReplay{Source: ThinkingSourceOpenAIResponses, EncryptedContent: "opaque"},
	}, nil); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("Messages stream accepted Responses replay, err=%v", err)
	}
}

func FuzzAnthropicRedactedThinking(f *testing.F) {
	for _, seed := range []string{"", "opaque", "密文\n\\\"", "\"&0"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data string) {
		if !utf8.ValidString(data) {
			return
		}
		encodedData, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		body := []byte(`{"model":"m","max_tokens":1,"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":` + string(encodedData) + `}]}]}`)
		request, err := DecodeRequest(ProtocolAnthropicMessages, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip, err := DecodeRequest(ProtocolAnthropicMessages, wire)
		if err != nil {
			t.Fatal(err)
		}
		if got := roundTrip.Messages[0].Content[0].Replay.RedactedData; got != data {
			t.Fatalf("round trip data=%q, want %q", got, data)
		}
	})
}
