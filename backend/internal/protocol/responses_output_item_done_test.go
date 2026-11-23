package protocol

import (
	"errors"
	"testing"
)

func TestResponsesOutputItemDoneRejectsMissingOrInvalidItem(t *testing.T) {
	for _, data := range []string{
		`{"type":"response.output_item.done","output_index":0}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":{}}}`,
	} {
		reader, err := NewStreamReader(ProtocolOpenAIResponses)
		if err != nil {
			t.Fatal(err)
		}
		frame := AppendSSENamedFrame(nil, "response.output_item.done", []byte(data))
		if err := reader.Feed(frame, func(StreamEvent) error { return nil }); !errors.Is(err, ErrProtocolViolation) {
			t.Errorf("accepted invalid output_item.done frame %s, err=%v", data, err)
		}
	}
}

func TestResponsesOutputItemDoneAcceptsCompletedTextSnapshot(t *testing.T) {
	reader, err := NewStreamReader(ProtocolOpenAIResponses)
	if err != nil {
		t.Fatal(err)
	}
	frame := AppendSSENamedFrame(nil, "response.output_item.done", []byte(`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"done","annotations":[]}]}}`))
	if err := reader.Feed(frame, func(StreamEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func FuzzResponsesOutputItemDone(f *testing.F) {
	f.Add([]byte(`{"type":"response.output_item.done","output_index":0}`))
	f.Add([]byte(`{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{}"}}`))
	f.Add([]byte(`{"type":"response.output_item.done","item":{"type":"unknown"}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		reader, err := NewStreamReader(ProtocolOpenAIResponses)
		if err != nil {
			t.Fatal(err)
		}
		frame := AppendSSENamedFrame(nil, "response.output_item.done", data)
		_ = reader.Feed(frame, func(StreamEvent) error { return nil })
	})
}
