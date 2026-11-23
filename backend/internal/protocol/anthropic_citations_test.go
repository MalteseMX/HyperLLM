package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestAnthropicCitationsRoundTripAndRejectOpenAITargets(t *testing.T) {
	body := []byte(`{"model":"claude-code","max_tokens":256,"messages":[{"role":"assistant","content":[{"citations":[{"type":"char_location","cited_text":"quoted source","document_index":0,"document_title":"notes.txt","start_char_index":4,"end_char_index":18}],"text":"quoted source","type":"text"}]}]}`)
	request, err := DecodeRequest(ProtocolAnthropicMessages, body)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeRequest(ProtocolAnthropicMessages, wire)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded.Messages[0].Content[0].AnthropicCitations, request.Messages[0].Content[0].AnthropicCitations) {
		t.Fatalf("request citations changed after round trip: %s", wire)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeRequest(target, request, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped request citations, err=%v", target, err)
		}
	}
}

func TestAnthropicResponseCitationsRoundTripAndRejectOpenAITargets(t *testing.T) {
	citations := []byte(`[{"type":"web_search_result_location","cited_text":"quoted source","url":"https://example.test/source","title":"Source"}]`)
	response := &Response{
		ID:    "msg_1",
		Model: "claude-model",
		Message: Message{Role: RoleAssistant, Content: []ContentBlock{{
			Type:               ContentText,
			Text:               RawTextFromString("quoted source"),
			AnthropicCitations: citations,
		}}},
		FinishReason: FinishStop,
	}
	wire, err := EncodeResponse(ProtocolAnthropicMessages, response, nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeResponse(ProtocolAnthropicMessages, wire)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded.Message.Content[0].AnthropicCitations, citations) {
		t.Fatalf("response citations changed after round trip: %s", wire)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped response citations, err=%v", target, err)
		}
	}
}

func TestAnthropicCitationsRequireTextBlockAndArray(t *testing.T) {
	for _, block := range []string{
		`{"type":"tool_use","id":"call_1","name":"lookup","input":{},"citations":[]}`,
		`{"type":"text","text":"quoted","citations":{}}`,
	} {
		body := []byte(`{"model":"m","max_tokens":32,"messages":[{"role":"user","content":[` + block + `]}]}`)
		if _, err := DecodeRequest(ProtocolAnthropicMessages, body); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("accepted invalid citations block %s, err=%v", block, err)
		}
	}
}

func FuzzAnthropicCitationsFieldOrder(f *testing.F) {
	f.Add("quoted source", "notes.txt", uint8(0))
	f.Add("path\ntext", "資料.txt", uint8(1))
	f.Add("<>&", "source", uint8(2))
	f.Fuzz(func(t *testing.T, citedText, title string, order uint8) {
		citedJSON, err := json.Marshal(citedText)
		if err != nil {
			t.Fatal(err)
		}
		titleJSON, err := json.Marshal(title)
		if err != nil {
			t.Fatal(err)
		}
		citationField := `"citations":[{"type":"char_location","cited_text":` + string(citedJSON) + `,"document_index":0,"document_title":` + string(titleJSON) + `,"start_char_index":0,"end_char_index":1}]`
		textField := `"text":` + string(citedJSON)
		if order%2 == 1 {
			citationField, textField = textField, citationField
		}
		body := []byte(`{"model":"m","max_tokens":64,"messages":[{"role":"user","content":[{"type":"text",` + citationField + `,` + textField + `}]}]}`)
		request, err := DecodeRequest(ProtocolAnthropicMessages, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeRequest(ProtocolAnthropicMessages, wire)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(decoded.Messages[0].Content[0].AnthropicCitations, request.Messages[0].Content[0].AnthropicCitations) {
			t.Fatalf("citations changed after fuzz round trip: %s", wire)
		}
	})
}

func TestAnthropicCitationDeltaRoundTripsAndRejectsOpenAITargets(t *testing.T) {
	citation := []byte(`{"type":"char_location","cited_text":"quoted source","document_index":0,"document_title":"notes.txt","start_char_index":0,"end_char_index":13}`)
	wire := anthropicCitationStream(citation)
	reader, err := NewStreamReader(ProtocolAnthropicMessages)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := reader.Feed(wire, func(ev StreamEvent) error {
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

	foundCitation := false
	writer, err := NewStreamWriter(ProtocolAnthropicMessages, StreamWriteContext{Model: "claude-model"})
	if err != nil {
		t.Fatal(err)
	}
	var output []byte
	for _, event := range events {
		if event.Kind == EventCitationsDelta {
			foundCitation = true
			if !bytes.Equal(event.Citation, citation) {
				t.Fatalf("citation changed while decoding: %s", event.Citation)
			}
		}
		output, err = writer.WriteEvent(event, output)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !foundCitation || !bytes.Contains(output, []byte(`"type":"citations_delta","citation":`+string(citation))) {
		t.Fatalf("citation delta missing after Messages stream round trip: %s", output)
	}

	event := StreamEvent{Kind: EventCitationsDelta, BlockIndex: 0, BlockType: ContentText, Citation: citation}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		writer, err := NewStreamWriter(target, StreamWriteContext{Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.WriteEvent(event, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped streaming citations, err=%v", target, err)
		}
	}
}

func anthropicCitationStream(citation []byte) []byte {
	wire := AppendSSENamedFrame(nil, "message_start", []byte(`{"type":"message_start","message":{"id":"msg_1","model":"m","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`))
	wire = AppendSSENamedFrame(wire, "content_block_start", []byte(`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`))
	delta := append([]byte(`{"type":"content_block_delta","index":0,"delta":{"type":"citations_delta","citation":`), citation...)
	delta = append(delta, '}', '}')
	wire = AppendSSENamedFrame(wire, "content_block_delta", delta)
	wire = AppendSSENamedFrame(wire, "content_block_stop", []byte(`{"type":"content_block_stop","index":0}`))
	wire = AppendSSENamedFrame(wire, "message_delta", []byte(`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":1}}`))
	return AppendSSENamedFrame(wire, "message_stop", []byte(`{"type":"message_stop"}`))
}

func TestAnthropicCitationDeltaRequiresStartedTextBlockAndCitationObject(t *testing.T) {
	for name, frame := range map[string][]byte{
		"unknown block":    AppendSSENamedFrame(nil, "content_block_delta", []byte(`{"type":"content_block_delta","index":4,"delta":{"type":"citations_delta","citation":{"type":"char_location"}}}`)),
		"missing citation": AppendSSENamedFrame(nil, "content_block_delta", []byte(`{"type":"content_block_delta","index":0,"delta":{"type":"citations_delta"}}`)),
		"invalid citation": AppendSSENamedFrame(nil, "content_block_delta", []byte(`{"type":"content_block_delta","index":0,"delta":{"type":"citations_delta","citation":[]}}`)),
	} {
		t.Run(name, func(t *testing.T) {
			reader, err := NewStreamReader(ProtocolAnthropicMessages)
			if err != nil {
				t.Fatal(err)
			}
			if err := reader.Feed(frame, func(StreamEvent) error { return nil }); !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("accepted invalid citation delta, err=%v", err)
			}
		})
	}
}

func FuzzAnthropicCitationDeltaChunkBoundaries(f *testing.F) {
	f.Add("quoted source", "notes.txt", uint8(0))
	f.Add("路径\ntext", "資料.txt", uint8(1))
	f.Add("<>&", "source", uint8(7))
	f.Fuzz(func(t *testing.T, citedText, title string, chunkSize uint8) {
		citedJSON, err := json.Marshal(citedText)
		if err != nil {
			t.Fatal(err)
		}
		titleJSON, err := json.Marshal(title)
		if err != nil {
			t.Fatal(err)
		}
		citation := []byte(`{"type":"char_location","cited_text":` + string(citedJSON) + `,"document_index":0,"document_title":` + string(titleJSON) + `,"start_char_index":0,"end_char_index":1}`)
		wire := anthropicCitationStream(citation)
		reader, err := NewStreamReader(ProtocolAnthropicMessages)
		if err != nil {
			t.Fatal(err)
		}
		var got []byte
		emit := func(ev StreamEvent) error {
			if ev.Kind == EventCitationsDelta {
				got = append(got[:0], ev.Citation...)
			}
			return nil
		}
		step := int(chunkSize%31) + 1
		for offset := 0; offset < len(wire); offset += step {
			if err := reader.Feed(wire[offset:min(offset+step, len(wire))], emit); err != nil {
				t.Fatal(err)
			}
		}
		if err := reader.Finish(emit); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, citation) {
			t.Fatalf("citation changed across chunk boundaries: got %s want %s", got, citation)
		}
	})
}
