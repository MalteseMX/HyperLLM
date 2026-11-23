package protocol

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func anthropicLifecycleFrame(eventName, data string) []byte {
	return AppendSSENamedFrame(nil, eventName, []byte(data))
}

func anthropicLifecycleMessageStart() []byte {
	return anthropicLifecycleFrame("message_start", `{"type":"message_start","message":{"id":"msg_1","model":"m","usage":{"input_tokens":1,"output_tokens":0}}}`)
}

func anthropicLifecycleBlockStart(blockType string) []byte {
	return anthropicLifecycleBlockStartAt(blockType, 0)
}

func anthropicLifecycleBlockStartAt(blockType string, index int) []byte {
	block := `{"type":"text","text":""}`
	if blockType == "tool_use" {
		block = `{"type":"tool_use","id":"call_1","name":"lookup","input":{}}`
	}
	return anthropicLifecycleFrame("content_block_start", `{"type":"content_block_start","index":`+strconv.Itoa(index)+`,"content_block":`+block+`}`)
}

func anthropicLifecycleBlockDelta(blockType, partial string) []byte {
	if blockType == "tool_use" {
		return anthropicLifecycleFrame("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":`+string(jsonx.AppendEscapedJSONString(nil, partial))+`}}`)
	}
	return anthropicLifecycleFrame("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`)
}

func anthropicLifecycleBlockStop() []byte {
	return anthropicLifecycleBlockStopAt(0)
}

func anthropicLifecycleBlockStopAt(index int) []byte {
	return anthropicLifecycleFrame("content_block_stop", `{"type":"content_block_stop","index":`+strconv.Itoa(index)+`}`)
}

func anthropicLifecycleMessageDelta(stopReason string) []byte {
	return anthropicLifecycleFrame("message_delta", `{"type":"message_delta","delta":{"stop_reason":"`+stopReason+`","stop_sequence":null},"usage":{"output_tokens":2}}`)
}

func anthropicLifecycleMessageStop() []byte {
	return anthropicLifecycleFrame("message_stop", `{"type":"message_stop"}`)
}

func anthropicLifecycleWire(blockType, partial, stopReason string, closeBlock bool) []byte {
	var wire []byte
	for _, frame := range [][]byte{
		anthropicLifecycleMessageStart(),
		anthropicLifecycleBlockStart(blockType),
		anthropicLifecycleBlockDelta(blockType, partial),
	} {
		wire = append(wire, frame...)
	}
	if closeBlock {
		wire = append(wire, anthropicLifecycleBlockStop()...)
	}
	wire = append(wire, anthropicLifecycleMessageDelta(stopReason)...)
	wire = append(wire, anthropicLifecycleMessageDelta(stopReason)...)
	wire = append(wire, anthropicLifecycleMessageStop()...)
	return wire
}

func TestAnthropicStreamLifecyclePreservesOpenFinalToolBlock(t *testing.T) {
	tests := []struct {
		stopReason string
		partial    string
		finish     FinishReason
	}{
		{stopReason: "tool_use", partial: `{"query":"done"}`, finish: FinishToolCalls},
		{stopReason: "max_tokens", partial: `{"query":`, finish: FinishLength},
	}

	for _, test := range tests {
		t.Run(test.stopReason, func(t *testing.T) {
			wire := anthropicLifecycleWire("tool_use", test.partial, test.stopReason, false)
			reader, err := NewStreamReader(ProtocolAnthropicMessages)
			if err != nil {
				t.Fatal(err)
			}
			var events []StreamEvent
			emit := func(event StreamEvent) error {
				events = append(events, event)
				return nil
			}
			if err := reader.Feed(wire, emit); err != nil {
				t.Fatal(err)
			}
			if err := reader.Finish(emit); err != nil {
				t.Fatal(err)
			}
			completion := events[len(events)-1]
			if completion.Kind != EventResponseCompleted || completion.FinishReason != test.finish || !completion.OpenToolCallBlock {
				t.Fatalf("open tool block metadata changed: %+v", completion)
			}

			writer, err := NewStreamWriter(ProtocolAnthropicMessages, StreamWriteContext{Model: "m"})
			if err != nil {
				t.Fatal(err)
			}
			var downstream []byte
			for _, event := range events {
				downstream, err = writer.WriteEvent(event, downstream)
				if err != nil {
					t.Fatal(err)
				}
			}
			if strings.Contains(string(downstream), "content_block_stop") {
				t.Fatalf("writer closed the documented open final tool block: %s", downstream)
			}

			downstreamReader, err := NewStreamReader(ProtocolAnthropicMessages)
			if err != nil {
				t.Fatal(err)
			}
			var downstreamCompletion StreamEvent
			downstreamEmit := func(event StreamEvent) error {
				if event.Kind == EventResponseCompleted {
					downstreamCompletion = event
				}
				return nil
			}
			if err := downstreamReader.Feed(downstream, downstreamEmit); err != nil {
				t.Fatal(err)
			}
			if err := downstreamReader.Finish(downstreamEmit); err != nil {
				t.Fatal(err)
			}
			if !downstreamCompletion.OpenToolCallBlock || downstreamCompletion.FinishReason != test.finish {
				t.Fatalf("writer did not preserve open tool block: %+v", downstreamCompletion)
			}
		})
	}
}

func TestAnthropicStreamLifecycleRejectsInvalidOrder(t *testing.T) {
	validStart := anthropicLifecycleMessageStart()
	validText := [][]byte{
		validStart,
		anthropicLifecycleBlockStart("text"),
		anthropicLifecycleBlockDelta("text", ""),
		anthropicLifecycleBlockStop(),
		anthropicLifecycleMessageDelta("end_turn"),
		anthropicLifecycleMessageStop(),
	}
	tests := []struct {
		name      string
		frames    [][]byte
		wantValid bool
	}{
		{
			name:   "block before message start",
			frames: [][]byte{anthropicLifecycleBlockStart("text")},
		},
		{
			name:   "duplicate message start",
			frames: [][]byte{validStart, anthropicLifecycleMessageStart()},
		},
		{
			name: "overlapping blocks",
			frames: [][]byte{
				validStart,
				anthropicLifecycleBlockStart("text"),
				anthropicLifecycleBlockStart("tool_use"),
			},
		},
		{
			name: "block indices must start at zero",
			frames: [][]byte{
				validStart,
				anthropicLifecycleBlockStartAt("text", 1),
			},
		},
		{
			name: "block indices cannot be reused",
			frames: [][]byte{
				validStart,
				anthropicLifecycleBlockStart("text"),
				anthropicLifecycleBlockStop(),
				anthropicLifecycleBlockStart("tool_use"),
			},
		},
		{
			name: "block start requires an index",
			frames: [][]byte{
				validStart,
				anthropicLifecycleFrame("content_block_start", `{"type":"content_block_start","content_block":{"type":"text","text":""}}`),
			},
		},
		{
			name: "block delta requires an index",
			frames: [][]byte{
				validStart,
				anthropicLifecycleBlockStart("text"),
				anthropicLifecycleFrame("content_block_delta", `{"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}`),
			},
		},
		{
			name: "block stop requires an index",
			frames: [][]byte{
				validStart,
				anthropicLifecycleBlockStart("text"),
				anthropicLifecycleFrame("content_block_stop", `{"type":"content_block_stop"}`),
			},
		},
		{
			name: "text block without stop",
			frames: [][]byte{
				validStart,
				anthropicLifecycleBlockStart("text"),
				anthropicLifecycleMessageDelta("end_turn"),
			},
		},
		{
			name:   "message stop without message delta",
			frames: [][]byte{validStart, anthropicLifecycleMessageStop()},
		},
		{
			name: "content after message delta",
			frames: [][]byte{
				validStart,
				anthropicLifecycleMessageDelta("end_turn"),
				anthropicLifecycleBlockStart("text"),
			},
		},
		{
			name: "block stop after message delta",
			frames: [][]byte{
				validStart,
				anthropicLifecycleBlockStart("tool_use"),
				anthropicLifecycleMessageDelta("max_tokens"),
				anthropicLifecycleBlockStop(),
			},
		},
		{name: "ordinary closed block sequence remains valid", frames: validText, wantValid: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader, err := NewStreamReader(ProtocolAnthropicMessages)
			if err != nil {
				t.Fatal(err)
			}
			emit := func(StreamEvent) error { return nil }
			for _, frame := range test.frames {
				err = reader.Feed(frame, emit)
				if err != nil {
					break
				}
			}
			if test.wantValid {
				if err != nil {
					t.Fatalf("valid order rejected: %v", err)
				}
				if err := reader.Finish(emit); err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("invalid event order accepted, err=%v", err)
			}
		})
	}
}

func FuzzAnthropicStreamLifecycleChunkBoundaries(f *testing.F) {
	f.Add(uint8(0), uint8(0), uint8(1))
	f.Add(uint8(0), uint8(1), uint8(7))
	f.Add(uint8(1), uint8(0), uint8(13))
	f.Fuzz(func(t *testing.T, blockSelector, reasonSelector, chunkSelector uint8) {
		blockType := "tool_use"
		partial := `{"query":"done"}`
		stopReason := "tool_use"
		closeBlock := false
		if blockSelector%2 == 1 {
			blockType = "text"
			stopReason = "end_turn"
			closeBlock = true
		}
		if reasonSelector%2 == 1 && blockType == "tool_use" {
			partial = `{"query":`
			stopReason = "max_tokens"
		}
		wire := anthropicLifecycleWire(blockType, partial, stopReason, closeBlock)
		reader, err := NewStreamReader(ProtocolAnthropicMessages)
		if err != nil {
			t.Fatal(err)
		}
		openToolBlock := false
		emit := func(event StreamEvent) error {
			if event.Kind == EventResponseCompleted {
				openToolBlock = event.OpenToolCallBlock
			}
			return nil
		}
		step := int(chunkSelector%31) + 1
		for offset := 0; offset < len(wire); offset += step {
			if err := reader.Feed(wire[offset:min(offset+step, len(wire))], emit); err != nil {
				t.Fatal(err)
			}
		}
		if err := reader.Finish(emit); err != nil {
			t.Fatal(err)
		}
		if openToolBlock != (blockType == "tool_use") {
			t.Fatalf("open tool block=%t for %s", openToolBlock, blockType)
		}
	})
}
