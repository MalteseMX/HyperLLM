package protocol

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestResponsesReasoningContentFieldOrder(t *testing.T) {
	items := []string{
		`{"type":"reasoning","id":"rs_1","summary":[{"type":"summary_text","text":"summary"}],"content":[{"type":"reasoning_text","text":"detail"}],"encrypted_content":"encrypted","status":"completed"}`,
		`{"content":[{"text":"detail","type":"reasoning_text"}],"summary":[{"text":"summary","type":"summary_text"}],"encrypted_content":"encrypted","status":"completed","id":"rs_1","type":"reasoning"}`,
	}
	want := ThinkingReplay{
		Source: ThinkingSourceOpenAIResponses, ID: "rs_1",
		Summary: []string{"summary"}, Content: []string{"detail"},
		EncryptedContent: "encrypted", Status: "completed",
	}
	for _, item := range items {
		req, err := DecodeRequest(ProtocolOpenAIResponses, []byte(`{"model":"m","input":[`+item+`]}`))
		if err != nil {
			t.Fatal(err)
		}
		block := req.Messages[0].Content[0]
		if !reflect.DeepEqual(block.Replay, want) || block.Thinking != "summarydetail" {
			t.Fatalf("request reasoning = %+v", block)
		}
		resp, err := DecodeResponse(ProtocolOpenAIResponses, []byte(`{"id":"resp_1","model":"m","status":"completed","output":[`+item+`]}`))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(resp.Message.Content[0].Replay, want) {
			t.Fatalf("response replay = %+v", resp.Message.Content[0].Replay)
		}
		reader, err := NewStreamReader(ProtocolOpenAIResponses)
		if err != nil {
			t.Fatal(err)
		}
		var completedReplay *ThinkingReplay
		wire := AppendSSENamedFrame(nil, "response.created", []byte(`{"type":"response.created","response":{"id":"resp_1","model":"m"}}`))
		wire = AppendSSENamedFrame(wire, "response.output_item.added", []byte(`{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","id":"rs_1","summary":[]}}`))
		wire = AppendSSENamedFrame(wire, "response.output_item.done", []byte(`{"type":"response.output_item.done","output_index":0,"item":`+item+`}`))
		wire = AppendSSENamedFrame(wire, "response.completed", []byte(`{"type":"response.completed","response":{"id":"resp_1","status":"completed"}}`))
		emit := func(ev StreamEvent) error {
			if ev.Kind == EventThinkingBlockCompleted {
				replay := ev.Replay
				completedReplay = &replay
			}
			return nil
		}
		if err := reader.Feed(wire, emit); err != nil {
			t.Fatal(err)
		}
		if err := reader.Finish(emit); err != nil {
			t.Fatal(err)
		}
		if completedReplay == nil || !reflect.DeepEqual(*completedReplay, want) {
			t.Fatalf("completed stream replay = %+v", completedReplay)
		}
	}
}

func TestResponsesReasoningEmptyContent(t *testing.T) {
	for _, field := range []string{"", `,"content":null`, `,"content":[]`} {
		body := []byte(`{"model":"m","input":[{"id":"rs_1"` + field + `,"type":"reasoning","summary":[],"encrypted_content":"encrypted"}]}`)
		req, err := DecodeRequest(ProtocolOpenAIResponses, body)
		if err != nil {
			t.Fatal(err)
		}
		replay := req.Messages[0].Content[0].Replay
		if (replay.Content != nil) != (field == `,"content":[]`) {
			t.Fatalf("content presence for %s = %#v", field, replay.Content)
		}
		encoded, err := EncodeRequest(ProtocolOpenAIResponses, req, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), `"content":[]`) != (field == `,"content":[]`) {
			t.Fatalf("content presence lost in %s", encoded)
		}
	}
}

func FuzzResponsesReasoningFieldOrder(f *testing.F) {
	f.Add("reasoning text", uint8(0))
	f.Add("中文\n\"\\😀", uint8(3))
	f.Fuzz(func(t *testing.T, text string, rotation uint8) {
		encodedText, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		fields := []string{
			`"type":"reasoning"`, `"id":"rs_1"`, `"summary":[]`,
			`"content":[{"text":` + string(encodedText) + `,"type":"reasoning_text"}]`,
			`"encrypted_content":"encrypted"`, `"status":"completed"`,
		}
		shift := int(rotation) % len(fields)
		fields = append(fields[shift:], fields[:shift]...)
		body := []byte(`{"model":"m","input":[{` + strings.Join(fields, ",") + `}]}`)
		req, err := DecodeRequest(ProtocolOpenAIResponses, body)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := EncodeRequest(ProtocolOpenAIResponses, req, nil)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip, err := DecodeRequest(ProtocolOpenAIResponses, encoded)
		if err != nil {
			t.Fatal(err)
		}
		storeFalse := false
		req.State.Store = &storeFalse
		if !reflect.DeepEqual(req, roundTrip) {
			t.Fatalf("reasoning round trip changed content for %s\nrequest=%#v\nroundtrip=%#v", body, req, roundTrip)
		}
	})
}
