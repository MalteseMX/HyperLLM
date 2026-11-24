package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func responsesIncompleteBody(status, reason string) []byte {
	details := "null"
	if reason != "" {
		details = `{"reason":"` + reason + `"}`
	}
	return []byte(`{"id":"resp_1","model":"m","status":"` + status + `","incomplete_details":` + details + `,"output":[{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"partial","annotations":[]}]}]}`)
}

func TestOpenAIResponsesIncompleteDetailsRoundTrip(t *testing.T) {
	for _, test := range []struct {
		reason string
		finish FinishReason
	}{
		{reason: "max_output_tokens", finish: FinishLength},
		{reason: "content_filter", finish: FinishContentFilter},
		{reason: "steered", finish: FinishLength},
	} {
		t.Run(test.reason, func(t *testing.T) {
			response, err := DecodeResponse(ProtocolOpenAIResponses, responsesIncompleteBody("incomplete", test.reason))
			if err != nil {
				t.Fatal(err)
			}
			if response.FinishReason != test.finish || !bytes.Contains(response.OpenAIResponsesIncompleteDetails, []byte(`"reason":"`+test.reason+`"`)) {
				t.Fatalf("incomplete response was not retained: %#v", response)
			}
			wire, err := EncodeResponse(ProtocolOpenAIResponses, response, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(wire, []byte(`"status":"incomplete"`)) || !bytes.Contains(wire, []byte(`"reason":"`+test.reason+`"`)) {
				t.Fatalf("Responses incomplete details changed: %s", wire)
			}
		})
	}
}

func TestOpenAIResponsesIncompleteDetailsCrossProtocolPolicy(t *testing.T) {
	maxTokens, err := DecodeResponse(ProtocolOpenAIResponses, responsesIncompleteBody("incomplete", "max_output_tokens"))
	if err != nil {
		t.Fatal(err)
	}
	chat, err := EncodeResponse(ProtocolOpenAIChat, maxTokens, nil)
	if err != nil || !strings.Contains(string(chat), `"finish_reason":"length"`) {
		t.Fatalf("max_output_tokens was not mapped to Chat length: %s err=%v", chat, err)
	}

	contentFilter, err := DecodeResponse(ProtocolOpenAIResponses, responsesIncompleteBody("incomplete", "content_filter"))
	if err != nil {
		t.Fatal(err)
	}
	chat, err = EncodeResponse(ProtocolOpenAIChat, contentFilter, nil)
	if err != nil || !strings.Contains(string(chat), `"finish_reason":"content_filter"`) {
		t.Fatalf("content_filter was not mapped to Chat: %s err=%v", chat, err)
	}
	anthropic, err := EncodeResponse(ProtocolAnthropicMessages, contentFilter, nil)
	if err != nil || !strings.Contains(string(anthropic), `"stop_reason":"refusal"`) {
		t.Fatalf("content_filter was not mapped to Anthropic refusal: %s err=%v", anthropic, err)
	}

	steered, err := DecodeResponse(ProtocolOpenAIResponses, responsesIncompleteBody("incomplete", "steered"))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolAnthropicMessages} {
		if _, err := EncodeResponse(target, steered, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s accepted unrepresentable steered incomplete reason: %v", target, err)
		}
	}
}

func TestOpenAIResponsesIncompleteDetailsRejectsInvalidPlacement(t *testing.T) {
	for _, body := range []string{
		`{"id":"r","status":"completed","incomplete_details":{"reason":"max_output_tokens"},"output":[]}`,
		`{"id":"r","status":"incomplete","incomplete_details":[],"output":[]}`,
	} {
		if _, err := DecodeResponse(ProtocolOpenAIResponses, []byte(body)); !errors.Is(err, ErrProtocolViolation) {
			t.Fatalf("accepted invalid incomplete_details body %s, err=%v", body, err)
		}
	}
}

func TestOpenAIResponsesIncompleteDetailsRoundTripsThroughSSE(t *testing.T) {
	wire := AppendSSENamedFrame(nil, "response.created", []byte(`{"type":"response.created","response":{"id":"resp_1","model":"m","status":"in_progress","output":[]}}`))
	wire = AppendSSENamedFrame(wire, "response.incomplete", []byte(`{"type":"response.incomplete","response":{"id":"resp_1","model":"m","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[]}}`))
	reader, err := NewStreamReader(ProtocolOpenAIResponses)
	if err != nil {
		t.Fatal(err)
	}
	var completion *StreamEvent
	if err := reader.Feed(wire, func(event StreamEvent) error {
		if event.Kind == EventResponseCompleted {
			copy := event
			completion = &copy
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reader.Finish(func(StreamEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if completion == nil || completion.FinishReason != FinishLength || !bytes.Contains(completion.OpenAIResponsesIncompleteDetails, []byte(`"reason":"max_output_tokens"`)) {
		t.Fatalf("SSE incomplete details were lost: %#v", completion)
	}
	writer, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	output, err := writer.WriteEvent(*completion, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(output, []byte(`"type":"response.incomplete"`)) || !bytes.Contains(output, []byte(`"reason":"max_output_tokens"`)) {
		t.Fatalf("SSE incomplete details changed after round trip: %s", output)
	}
}

func FuzzOpenAIResponsesIncompleteDetails(f *testing.F) {
	f.Add("max_output_tokens", uint8(0))
	f.Add("content_filter", uint8(1))
	f.Add("future_reason", uint8(2))
	f.Add("", uint8(3))
	f.Fuzz(func(t *testing.T, reason string, variant uint8) {
		reason = strings.ToValidUTF8(reason, "\uFFFD")
		reasonJSON, err := json.Marshal(reason)
		if err != nil {
			t.Fatal(err)
		}
		details := []byte(`{"reason":` + string(reasonJSON) + `}`)
		if variant%2 == 1 {
			details = []byte(`{"extra":true,"reason":` + string(reasonJSON) + `}`)
		}
		body := []byte(`{"id":"r","model":"m","status":"incomplete","incomplete_details":` + string(details) + `,"output":[]}`)
		response, err := DecodeResponse(ProtocolOpenAIResponses, body)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parseOpenAIResponsesIncompleteDetails(response.OpenAIResponsesIncompleteDetails)
		if err != nil || !parsed.object || !parsed.hasReason || parsed.reason != reason {
			t.Fatalf("incomplete reason changed while decoding: %#v err=%v", response.OpenAIResponsesIncompleteDetails, err)
		}
		wire, err := EncodeResponse(ProtocolOpenAIResponses, response, nil)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeResponse(ProtocolOpenAIResponses, wire)
		if err != nil {
			t.Fatal(err)
		}
		back, err := parseOpenAIResponsesIncompleteDetails(decoded.OpenAIResponsesIncompleteDetails)
		if err != nil || back.reason != reason {
			t.Fatalf("incomplete reason changed after round trip: %s", wire)
		}
	})
}
