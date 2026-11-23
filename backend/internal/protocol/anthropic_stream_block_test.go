package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func anthropicStreamBlockFixture(blockType string) []byte {
	var block string
	switch blockType {
	case "text":
		block = `{"type":"text","text":""}`
	case "thinking":
		block = `{"type":"thinking","thinking":"","signature":"sig"}`
	case "redacted_thinking":
		block = `{"type":"redacted_thinking","data":"opaque"}`
	case "tool_use":
		block = `{"type":"tool_use","id":"call_1","name":"lookup","input":{}}`
	default:
		panic("unsupported test block type")
	}
	start := AppendSSENamedFrame(nil, "message_start", []byte(`{"type":"message_start","message":{"id":"msg_1","model":"m","usage":{"input_tokens":1,"output_tokens":0}}}`))
	return AppendSSENamedFrame(start, "content_block_start", []byte(fmt.Sprintf(
		`{"type":"content_block_start","index":0,"content_block":%s}`, block)))
}

func anthropicStreamDeltaFixture(deltaType string) []byte {
	var field string
	var value any
	switch deltaType {
	case "text_delta":
		field, value = "text", "delta"
	case "thinking_delta":
		field, value = "thinking", "delta"
	case "signature_delta":
		field, value = "signature", "sig-delta"
	case "input_json_delta":
		field, value = "partial_json", `{"q":1}`
	case "citations_delta":
		field, value = "citation", map[string]string{"type": "char_location"}
	case "unknown_delta":
		field, value = "value", "unknown"
	default:
		panic("unsupported test delta type")
	}
	data, err := json.Marshal(map[string]any{
		"type":  "content_block_delta",
		"index": 0,
		"delta": map[string]any{"type": deltaType, field: value},
	})
	if err != nil {
		panic(err)
	}
	return AppendSSENamedFrame(nil, "content_block_delta", data)
}

func anthropicDeltaMatchesBlock(blockType, deltaType string) bool {
	switch blockType {
	case "text":
		return deltaType == "text_delta" || deltaType == "citations_delta"
	case "thinking":
		return deltaType == "thinking_delta" || deltaType == "signature_delta"
	case "tool_use":
		return deltaType == "input_json_delta"
	default:
		return false
	}
}

func TestAnthropicContentBlockDeltasMatchActiveBlockType(t *testing.T) {
	blockTypes := []string{"text", "thinking", "redacted_thinking", "tool_use"}
	deltaTypes := []string{"text_delta", "thinking_delta", "signature_delta", "input_json_delta", "citations_delta", "unknown_delta"}

	for _, blockType := range blockTypes {
		for _, deltaType := range deltaTypes {
			t.Run(blockType+"/"+deltaType, func(t *testing.T) {
				reader, err := NewStreamReader(ProtocolAnthropicMessages)
				if err != nil {
					t.Fatal(err)
				}
				emit := func(StreamEvent) error { return nil }
				if err := reader.Feed(anthropicStreamBlockFixture(blockType), emit); err != nil {
					t.Fatal(err)
				}
				err = reader.Feed(anthropicStreamDeltaFixture(deltaType), emit)
				if anthropicDeltaMatchesBlock(blockType, deltaType) {
					if err != nil {
						t.Fatalf("valid delta rejected: %v", err)
					}
				} else if !errors.Is(err, ErrProtocolViolation) {
					t.Fatalf("invalid block/delta pair accepted, err=%v", err)
				}
			})
		}
	}
}

func FuzzAnthropicContentBlockDeltaChunkBoundaries(f *testing.F) {
	f.Add(uint8(0), uint8(0), uint8(1))
	f.Add(uint8(0), uint8(4), uint8(7))
	f.Add(uint8(1), uint8(1), uint8(3))
	f.Add(uint8(1), uint8(2), uint8(13))
	f.Add(uint8(2), uint8(1), uint8(2))
	f.Add(uint8(3), uint8(3), uint8(19))
	f.Add(uint8(3), uint8(0), uint8(31))

	f.Fuzz(func(t *testing.T, blockSelector, deltaSelector, chunkSelector uint8) {
		blockTypes := []string{"text", "thinking", "redacted_thinking", "tool_use"}
		deltaTypes := []string{"text_delta", "thinking_delta", "signature_delta", "input_json_delta", "citations_delta", "unknown_delta"}
		blockType := blockTypes[int(blockSelector)%len(blockTypes)]
		deltaType := deltaTypes[int(deltaSelector)%len(deltaTypes)]
		wire := append(anthropicStreamBlockFixture(blockType), anthropicStreamDeltaFixture(deltaType)...)

		reader, err := NewStreamReader(ProtocolAnthropicMessages)
		if err != nil {
			t.Fatal(err)
		}
		emit := func(StreamEvent) error { return nil }
		step := int(chunkSelector%31) + 1
		for offset := 0; offset < len(wire); offset += step {
			err = reader.Feed(wire[offset:min(offset+step, len(wire))], emit)
			if err != nil {
				break
			}
		}

		if anthropicDeltaMatchesBlock(blockType, deltaType) {
			if err != nil {
				t.Fatalf("valid delta rejected for chunk size %d: %v", step, err)
			}
		} else if !errors.Is(err, ErrProtocolViolation) {
			t.Fatalf("invalid block/delta pair accepted for chunk size %d, err=%v", step, err)
		}
	})
}
