package protocol

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"unicode/utf8"
)

func responsesSnapshotEvents(text, args string) []StreamEvent {
	return []StreamEvent{
		{Kind: EventResponseStart, ResponseID: "r", Model: "m"},
		{Kind: EventContentBlockStart, BlockIndex: 0, BlockType: ContentThinking, Replay: ThinkingReplay{Source: ThinkingSourceOpenAIResponses, ID: "rs_1"}},
		{Kind: EventContentBlockDelta, BlockIndex: 0, BlockType: ContentThinking, Thinking: "first"},
		{Kind: EventContentBlockDelta, BlockIndex: 0, BlockType: ContentThinking, Thinking: " second"},
		{Kind: EventThinkingBlockCompleted, BlockIndex: 0, Replay: ThinkingReplay{Source: ThinkingSourceOpenAIResponses, ID: "rs_1", Summary: []string{"first second"}, EncryptedContent: "opaque"}},
		{Kind: EventContentBlockStop, BlockIndex: 0},
		{Kind: EventContentBlockStart, BlockIndex: 1, BlockType: ContentText},
		{Kind: EventContentBlockDelta, BlockIndex: 1, BlockType: ContentText, TextDelta: text},
		{Kind: EventContentBlockStop, BlockIndex: 1},
		{Kind: EventContentBlockStart, BlockIndex: 2, BlockType: ContentRefusal},
		{Kind: EventContentBlockDelta, BlockIndex: 2, BlockType: ContentRefusal, TextDelta: "refusal"},
		{Kind: EventContentBlockStop, BlockIndex: 2},
		{Kind: EventContentBlockStart, BlockIndex: 3, BlockType: ContentToolCall, ToolCallID: "call_1", ToolName: "lookup"},
		{Kind: EventToolInputDelta, BlockIndex: 3, ToolArgsJSON: args},
		{Kind: EventContentBlockStop, BlockIndex: 3},
		{Kind: EventResponseCompleted, FinishReason: FinishToolCalls},
	}
}

func TestResponsesStreamCompletedSnapshots(t *testing.T) {
	writer, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	var wire []byte
	for _, ev := range responsesSnapshotEvents("hello\n中文", `{"q":"value"}`) {
		wire, err = writer.WriteEvent(ev, wire)
		if err != nil {
			t.Fatal(err)
		}
	}
	var items []any
	var terminal []any
	seen := make(map[string]int)
	sequence := 0
	decoder := NewSseDecoder()
	err = decoder.Feed(wire, func(event, data []byte) error {
		if string(data) == "[DONE]" {
			return nil
		}
		var frame map[string]any
		if err := json.Unmarshal(data, &frame); err != nil {
			t.Fatal(err)
		}
		if got, ok := frame["sequence_number"].(float64); !ok || int(got) != sequence {
			t.Fatalf("event %s sequence=%v, want %d", event, frame["sequence_number"], sequence)
		}
		sequence++
		seen[string(event)]++
		switch string(event) {
		case "response.output_text.done":
			if frame["text"] != "hello\n中文" {
				t.Fatalf("text snapshot=%v", frame)
			}
			if logs, ok := frame["logprobs"].([]any); !ok || len(logs) != 0 {
				t.Fatalf("text logprobs=%v", frame["logprobs"])
			}
		case "response.content_part.done":
			if frame["part"] == nil {
				t.Fatalf("missing part snapshot %v", frame)
			}
		case "response.function_call_arguments.done":
			if frame["arguments"] != `{"q":"value"}` {
				t.Fatalf("arguments snapshot=%v", frame)
			}
		case "response.output_item.done":
			items = append(items, frame["item"])
		case "response.completed":
			terminal, _ = frame["response"].(map[string]any)["output"].([]any)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || !reflect.DeepEqual(items, terminal) {
		t.Fatalf("done items=%v terminal=%v", items, terminal)
	}
	for _, event := range []string{"response.output_text.done", "response.refusal.done", "response.function_call_arguments.done", "response.reasoning_summary_text.done"} {
		if seen[event] != 1 {
			t.Fatalf("%s count=%d", event, seen[event])
		}
	}
}

func FuzzResponsesStreamSnapshots(f *testing.F) {
	f.Add("hello", `{"q":1}`)
	f.Add("line\nbreak", "not yet valid {")
	f.Fuzz(func(t *testing.T, text, arguments string) {
		if !utf8.ValidString(text) || !utf8.ValidString(arguments) {
			return
		}
		writer, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		var wire []byte
		for _, event := range responsesSnapshotEvents(text, arguments) {
			wire, err = writer.WriteEvent(event, wire)
			if err != nil {
				t.Fatal(err)
			}
		}
		var completed []any
		var doneItems []any
		sequence := 0
		decoder := NewSseDecoder()
		if err := decoder.Feed(wire, func(_, data []byte) error {
			if string(data) == "[DONE]" {
				return nil
			}
			var frame map[string]any
			if err := json.Unmarshal(data, &frame); err != nil {
				return err
			}
			if number, ok := frame["sequence_number"].(float64); !ok || int(number) != sequence {
				return errors.New("non-contiguous Responses sequence number")
			}
			sequence++
			if frame["type"] == "response.output_item.done" {
				doneItems = append(doneItems, frame["item"])
			}
			if frame["type"] == "response.completed" {
				completed, _ = frame["response"].(map[string]any)["output"].([]any)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(doneItems, completed) {
			t.Fatalf("done items and terminal output differ")
		}
	})
}
