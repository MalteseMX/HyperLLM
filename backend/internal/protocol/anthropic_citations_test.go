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
