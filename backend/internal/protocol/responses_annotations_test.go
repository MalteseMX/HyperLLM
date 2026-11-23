package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestResponsesAnnotationsRoundTripAndRejectOtherProtocols(t *testing.T) {
	annotations := []byte(`[{"type":"url_citation","url":"https://example.test/source","title":"Source","start_index":0,"end_index":6},{"type":"file_citation","file_id":"file_1","filename":"report.pdf","index":7}]`)
	body := []byte(`{"id":"resp_1","object":"response","model":"gpt-5","status":"completed","output":[{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"Answer source","annotations":` + string(annotations) + `}]}]}`)
	response, err := DecodeResponse(ProtocolOpenAIResponses, body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(response.Message.Content[0].OpenAIResponsesAnnotations, annotations) {
		t.Fatalf("annotations changed during decode: %s", response.Message.Content[0].OpenAIResponsesAnnotations)
	}
	wire, err := EncodeResponse(ProtocolOpenAIResponses, response, nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeResponse(ProtocolOpenAIResponses, wire)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded.Message.Content[0].OpenAIResponsesAnnotations, annotations) {
		t.Fatalf("annotations changed after Responses round trip: %s", wire)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolAnthropicMessages} {
		if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped output annotations, err=%v", target, err)
		}
	}
}

func TestResponsesAssistantHistoryPreservesAnnotations(t *testing.T) {
	body := []byte(`{"model":"gpt-5","input":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"source","annotations":[{"type":"url_citation","url":"https://example.test","title":"Source","start_index":0,"end_index":6}]}]},{"type":"message","role":"user","content":[{"type":"input_text","text":"continue"}]}]}`)
	request, err := DecodeRequest(ProtocolOpenAIResponses, body)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := EncodeRequest(ProtocolOpenAIResponses, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(wire, []byte(`"annotations":[{"type":"url_citation"`)) {
		t.Fatalf("assistant history annotations were dropped: %s", wire)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolAnthropicMessages} {
		if _, err := EncodeRequest(target, request, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped assistant history annotations, err=%v", target, err)
		}
	}
}

func TestResponsesAnnotationsRequireOutputTextArray(t *testing.T) {
	for _, content := range []string{
		`{"type":"output_text","text":"answer","annotations":{}}`,
		`{"type":"output_text","text":"answer","annotations":["citation"]}`,
		`{"type":"input_text","text":"question","annotations":[{"type":"url_citation"}]}`,
	} {
		body := []byte(`{"id":"resp_1","model":"m","status":"completed","output":[{"type":"message","id":"msg_1","role":"assistant","content":[` + content + `]}]}`)
		if _, err := DecodeResponse(ProtocolOpenAIResponses, body); !errors.Is(err, ErrProtocolViolation) {
			t.Fatalf("accepted malformed output annotation part %s, err=%v", content, err)
		}
	}
}

func TestResponsesAnnotationStreamRoundTrip(t *testing.T) {
	annotation := []byte(`{"type":"url_citation","url":"https://example.test/source","title":"Source","start_index":0,"end_index":6}`)
	wire := responsesAnnotationStream(annotation)
	reader, err := NewStreamReader(ProtocolOpenAIResponses)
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
	writer, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "gpt-5"})
	if err != nil {
		t.Fatal(err)
	}
	var output []byte
	foundAnnotation := false
	for _, event := range events {
		if event.Kind == EventResponsesAnnotation {
			foundAnnotation = true
			if !bytes.Equal(event.Annotation, annotation) || event.AnnotationIndex != 0 {
				t.Fatalf("annotation event changed: %#v", event)
			}
		}
		output, err = writer.WriteEvent(event, output)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !foundAnnotation || !bytes.Contains(output, annotation) || !strings.Contains(string(output), `"annotations":[{"type":"url_citation"`) {
		t.Fatalf("annotation was lost from Responses stream: %s", output)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolAnthropicMessages} {
		writer, err := NewStreamWriter(target, StreamWriteContext{Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		annotationEvent := StreamEvent{Kind: EventResponsesAnnotation, BlockIndex: 0, Annotation: annotation}
		if _, err := writer.WriteEvent(annotationEvent, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped a Responses annotation, err=%v", target, err)
		}
	}
}

func TestResponsesAnnotationStreamRequiresOrderedContentPartIndexes(t *testing.T) {
	for name, event := range map[string][]byte{
		"missing annotation index":       AppendSSENamedFrame(nil, "response.output_text.annotation.added", []byte(`{"type":"response.output_text.annotation.added","item_id":"msg_1","output_index":0,"content_index":0,"annotation":{"type":"url_citation"}}`)),
		"noncontiguous annotation index": AppendSSENamedFrame(nil, "response.output_text.annotation.added", []byte(`{"type":"response.output_text.annotation.added","item_id":"msg_1","output_index":0,"content_index":0,"annotation_index":1,"annotation":{"type":"url_citation"}}`)),
	} {
		t.Run(name, func(t *testing.T) {
			reader, err := NewStreamReader(ProtocolOpenAIResponses)
			if err != nil {
				t.Fatal(err)
			}
			start := AppendSSENamedFrame(nil, "response.content_part.added", []byte(`{"type":"response.content_part.added","item_id":"msg_1","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}`))
			start = append(start, event...)
			if err := reader.Feed(start, func(StreamEvent) error { return nil }); !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("accepted invalid annotation event, err=%v", err)
			}
		})
	}
}

func responsesAnnotationStream(annotation []byte) []byte {
	wire := AppendSSENamedFrame(nil, "response.created", []byte(`{"type":"response.created","response":{"id":"resp_1","model":"gpt-5"}}`))
	wire = AppendSSENamedFrame(wire, "response.output_item.added", []byte(`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","status":"in_progress","content":[]}}`))
	wire = AppendSSENamedFrame(wire, "response.content_part.added", []byte(`{"type":"response.content_part.added","item_id":"msg_1","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}`))
	wire = AppendSSENamedFrame(wire, "response.output_text.delta", []byte(`{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"Answer"}`))
	delta := append([]byte(`{"type":"response.output_text.annotation.added","item_id":"msg_1","output_index":0,"content_index":0,"annotation_index":0,"annotation":`), annotation...)
	delta = append(delta, '}')
	wire = AppendSSENamedFrame(wire, "response.output_text.annotation.added", delta)
	part := `{"type":"output_text","text":"Answer","annotations":[` + string(annotation) + `]}`
	wire = AppendSSENamedFrame(wire, "response.output_text.done", []byte(`{"type":"response.output_text.done","item_id":"msg_1","output_index":0,"content_index":0,"text":"Answer","logprobs":[]}`))
	wire = AppendSSENamedFrame(wire, "response.content_part.done", []byte(`{"type":"response.content_part.done","item_id":"msg_1","output_index":0,"content_index":0,"part":`+part+`}`))
	item := `{"type":"message","id":"msg_1","status":"completed","role":"assistant","content":[` + part + `]}`
	wire = AppendSSENamedFrame(wire, "response.output_item.done", []byte(`{"type":"response.output_item.done","output_index":0,"item":`+item+`}`))
	wire = AppendSSENamedFrame(wire, "response.completed", []byte(`{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`))
	return append(wire, FrameOpenAIDone...)
}

func FuzzResponsesAnnotationFieldOrder(f *testing.F) {
	f.Add("Answer", "https://example.test/source", "Source", uint8(0))
	f.Add("引用", "https://example.test/資料", "資料", uint8(1))
	f.Add("<>&", "https://example.test/", "<&>", uint8(2))
	f.Fuzz(func(t *testing.T, text, url, title string, order uint8) {
		textJSON, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		urlJSON, err := json.Marshal(url)
		if err != nil {
			t.Fatal(err)
		}
		titleJSON, err := json.Marshal(title)
		if err != nil {
			t.Fatal(err)
		}
		annotation := `{"type":"url_citation","url":` + string(urlJSON) + `,"title":` + string(titleJSON) + `,"start_index":0,"end_index":1}`
		partFields := []string{`"type":"output_text"`, `"text":` + string(textJSON), `"annotations":[` + annotation + `]`}
		if order%2 == 1 {
			partFields[0], partFields[2] = partFields[2], partFields[0]
		}
		body := []byte(`{"id":"resp_1","model":"m","status":"completed","output":[{"type":"message","id":"msg_1","role":"assistant","content":[{` + strings.Join(partFields, ",") + `}]}]}`)
		response, err := DecodeResponse(ProtocolOpenAIResponses, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeResponse(ProtocolOpenAIResponses, response, nil)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeResponse(ProtocolOpenAIResponses, wire)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(decoded.Message.Content[0].OpenAIResponsesAnnotations, response.Message.Content[0].OpenAIResponsesAnnotations) {
			t.Fatalf("annotation changed after fuzz round trip: %s", wire)
		}
	})
}

func FuzzResponsesAnnotationStreamChunkBoundaries(f *testing.F) {
	f.Add("https://example.test/source", "Source", uint8(1))
	f.Add("https://example.test/資料", "資料", uint8(7))
	f.Add("https://example.test/", "<>&", uint8(31))
	f.Fuzz(func(t *testing.T, url, title string, chunkSize uint8) {
		urlJSON, err := json.Marshal(url)
		if err != nil {
			t.Fatal(err)
		}
		titleJSON, err := json.Marshal(title)
		if err != nil {
			t.Fatal(err)
		}
		annotation := []byte(`{"type":"url_citation","url":` + string(urlJSON) + `,"title":` + string(titleJSON) + `,"start_index":0,"end_index":1}`)
		wire := responsesAnnotationStream(annotation)
		reader, err := NewStreamReader(ProtocolOpenAIResponses)
		if err != nil {
			t.Fatal(err)
		}
		var decoded []byte
		emit := func(event StreamEvent) error {
			if event.Kind == EventResponsesAnnotation {
				decoded = append(decoded[:0], event.Annotation...)
			}
			return nil
		}
		step := int(chunkSize%37) + 1
		for offset := 0; offset < len(wire); offset += step {
			if err := reader.Feed(wire[offset:min(offset+step, len(wire))], emit); err != nil {
				t.Fatal(err)
			}
		}
		if err := reader.Finish(emit); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(decoded, annotation) {
			t.Fatalf("annotation changed across SSE chunks: got %s want %s", decoded, annotation)
		}
	})
}
