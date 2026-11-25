package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestCodexResponsesToolLoopPreservesPhaseAndHistory(t *testing.T) {
	body := []byte(`{"model":"gpt-5","input":[
{"type":"message","role":"user","content":"inspect"},
{"type":"message","role":"assistant","status":"completed","phase":"commentary","content":[{"type":"output_text","text":"I will inspect both files.","annotations":[]}]},
{"type":"reasoning","id":"rs_1","status":"completed","summary":[{"type":"summary_text","text":"checking"}],"encrypted_content":"enc_1"},
{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read_file","arguments":"{\"path\":\"a.go\"}","status":"completed"},
{"type":"function_call","id":"fc_2","call_id":"call_2","name":"read_file","arguments":"{\"path\":\"b.go\"}","status":"completed"},
{"type":"function_call_output","call_id":"call_1","output":"a"},
{"type":"function_call_output","call_id":"call_2","output":"b"},
{"type":"message","role":"assistant","status":"completed","phase":"final_answer","content":[{"type":"output_text","text":"Done.","annotations":[]}]}
]}`)

	req, err := DecodeRequest(ProtocolOpenAIResponses, body)
	if err != nil {
		t.Fatal(err)
	}
	if len(req.Messages) != 8 {
		t.Fatalf("decoded %d messages, want 8", len(req.Messages))
	}
	if req.Messages[1].OpenAIResponsesPhase != "commentary" || req.Messages[7].OpenAIResponsesPhase != "final_answer" {
		t.Fatalf("assistant phases were not decoded: %+v %+v", req.Messages[1], req.Messages[7])
	}
	if got := req.Messages[2].Content[0].Replay.EncryptedContent; got != "enc_1" {
		t.Fatalf("reasoning replay lost encrypted_content: %q", got)
	}
	if got := req.Messages[3].Content[0].ToolCallID; got != "call_1" {
		t.Fatalf("first parallel call id changed: %q", got)
	}
	if got := req.Messages[4].Content[0].ToolCallID; got != "call_2" {
		t.Fatalf("second parallel call id changed: %q", got)
	}

	replayed, err := EncodeRequest(ProtocolOpenAIResponses, req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(replayed, []byte(`"phase":"commentary"`)) || !bytes.Contains(replayed, []byte(`"phase":"final_answer"`)) {
		t.Fatalf("Responses replay dropped assistant phases: %s", replayed)
	}
	if !bytes.Contains(replayed, []byte(`"encrypted_content":"enc_1"`)) ||
		!bytes.Contains(replayed, []byte(`"call_id":"call_1"`)) ||
		!bytes.Contains(replayed, []byte(`"call_id":"call_2"`)) {
		t.Fatalf("Responses replay dropped tool or reasoning history: %s", replayed)
	}
	redecoded, err := DecodeRequest(ProtocolOpenAIResponses, replayed)
	if err != nil {
		t.Fatal(err)
	}
	if redecoded.Messages[1].OpenAIResponsesPhase != "commentary" || redecoded.Messages[7].OpenAIResponsesPhase != "final_answer" {
		t.Fatalf("replayed phases changed: %+v %+v", redecoded.Messages[1], redecoded.Messages[7])
	}

	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolAnthropicMessages} {
		if _, err := EncodeRequest(target, req, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s accepted Responses phase metadata, err=%v", target, err)
		}
	}
}

func TestCodexResponsesPhasePreservedSyncAndStream(t *testing.T) {
	responseBody := []byte(`{"id":"resp_1","model":"gpt-5","status":"completed","output":[
{"type":"message","id":"msg_1","role":"assistant","status":"completed","phase":"commentary","content":[{"type":"output_text","text":"working","annotations":[]}]},
{"type":"message","id":"msg_2","role":"assistant","status":"completed","phase":"final_answer","content":[{"type":"output_text","text":"done","annotations":[]}]}
]}`)
	resp, err := DecodeResponse(ProtocolOpenAIResponses, responseBody)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Message.Content) != 2 || resp.Message.Content[0].OpenAIResponsesPhase != "commentary" || resp.Message.Content[1].OpenAIResponsesPhase != "final_answer" {
		t.Fatalf("sync response phases were not preserved: %+v", resp.Message.Content)
	}
	replayed, err := EncodeResponse(ProtocolOpenAIResponses, resp, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Output []struct {
			Phase string `json:"phase"`
		} `json:"output"`
	}
	if err := json.Unmarshal(replayed, &wire); err != nil {
		t.Fatal(err)
	}
	if len(wire.Output) != 2 || wire.Output[0].Phase != "commentary" || wire.Output[1].Phase != "final_answer" {
		t.Fatalf("sync response replay phases changed: %+v", wire.Output)
	}

	var stream []byte
	stream = AppendSSENamedFrame(stream, "response.created", []byte(`{"type":"response.created","response":{"id":"resp_1","model":"gpt-5"}}`))
	stream = AppendSSENamedFrame(stream, "response.output_item.added", []byte(`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_1","status":"in_progress","role":"assistant","phase":"commentary","content":[]}}`))
	stream = AppendSSENamedFrame(stream, "response.content_part.added", []byte(`{"type":"response.content_part.added","item_id":"msg_1","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}`))
	stream = AppendSSENamedFrame(stream, "response.output_text.delta", []byte(`{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"working"}`))
	stream = AppendSSENamedFrame(stream, "response.content_part.done", []byte(`{"type":"response.content_part.done","item_id":"msg_1","output_index":0,"content_index":0}`))
	stream = AppendSSENamedFrame(stream, "response.output_item.done", []byte(`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_1","status":"completed","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"working","annotations":[]}]}}`))
	stream = AppendSSENamedFrame(stream, "response.completed", []byte(`{"type":"response.completed","response":{"id":"resp_1","status":"completed"}}`))

	reader, err := NewStreamReader(ProtocolOpenAIResponses)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := reader.Feed(stream, func(ev StreamEvent) error {
		events = append(events, ev)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reader.Finish(func(ev StreamEvent) error {
		events = append(events, ev)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var sawPhase bool
	for _, ev := range events {
		if ev.Kind == EventContentBlockStart && ev.OpenAIResponsesPhase == "commentary" {
			sawPhase = true
		}
	}
	if !sawPhase {
		t.Fatalf("stream reader lost message phase: %+v", events)
	}
	writer, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "gpt-5"})
	if err != nil {
		t.Fatal(err)
	}
	var downstream []byte
	for _, ev := range events {
		downstream, err = writer.WriteEvent(ev, downstream)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Contains(downstream, []byte(`"phase":"commentary"`)) {
		t.Fatalf("stream writer lost message phase: %s", downstream)
	}
}

func FuzzCodexResponsesPhase(f *testing.F) {
	f.Add("commentary")
	f.Add("final_answer")
	f.Fuzz(func(t *testing.T, phase string) {
		phase = strings.ToValidUTF8(phase, "\uFFFD")
		if phase == "" {
			return
		}
		body := []byte(`{"model":"m","input":[{"type":"message","role":"assistant","phase":` + string(jsonMarshalString(phase)) + `,"content":"ok"}]}`)
		req, err := DecodeRequest(ProtocolOpenAIResponses, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeRequest(ProtocolOpenAIResponses, req, nil)
		if err != nil {
			t.Fatal(err)
		}
		back, err := DecodeRequest(ProtocolOpenAIResponses, wire)
		if err != nil {
			t.Fatal(err)
		}
		if got := back.Messages[0].OpenAIResponsesPhase; got != phase {
			t.Fatalf("phase %q became %q", phase, got)
		}
	})
}

func jsonMarshalString(value string) []byte {
	b, _ := json.Marshal(value)
	return b
}
