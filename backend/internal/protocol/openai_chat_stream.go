package protocol

import (
	"fmt"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

type openAIChatStreamReader struct {
	sse           *SseDecoder
	started       bool
	nextBlockIdx  int
	textBlockOpen bool
	textBlockIdx  int
	toolBlocks    map[int]int // upstream tool index -> canonical block index
	pendingFinish *FinishReason
	completed     bool
}

func newOpenAIChatStreamReader() *openAIChatStreamReader {
	return &openAIChatStreamReader{
		sse:        NewSseDecoder(),
		toolBlocks: make(map[int]int),
	}
}

func (r *openAIChatStreamReader) Feed(chunk []byte, emit func(StreamEvent) error) error {
	return r.sse.Feed(chunk, func(_, data []byte) error {
		if string(data) == "[DONE]" {
			return r.flushCompletion(emit)
		}
		return r.handlePayload(data, emit)
	})
}

func (r *openAIChatStreamReader) Finish(emit func(StreamEvent) error) error {
	if err := r.sse.Finish(); err != nil {
		return err
	}
	if !r.completed {
		return NewProtocolViolationError("openai_chat SSE stream ended without [DONE] or error")
	}
	return nil
}

func (r *openAIChatStreamReader) flushCompletion(emit func(StreamEvent) error) error {
	if r.completed {
		return nil
	}
	if r.pendingFinish == nil {
		return NewProtocolViolationError("openai_chat [DONE] arrived without finish_reason")
	}
	r.completed = true
	if r.textBlockOpen {
		if err := emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: r.textBlockIdx}); err != nil {
			return err
		}
		r.textBlockOpen = false
	}
	for _, bIdx := range r.toolBlocks {
		if err := emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: bIdx}); err != nil {
			return err
		}
	}
	clear(r.toolBlocks)
	fr := FinishStop
	if r.pendingFinish != nil {
		fr = *r.pendingFinish
	}
	return emit(StreamEvent{Kind: EventResponseCompleted, FinishReason: fr})
}

func (r *openAIChatStreamReader) handlePayload(data []byte, emit func(StreamEvent) error) error {
	if r.completed {
		return NewProtocolViolationError("openai_chat emitted an event after termination")
	}
	cur := jsonx.NewCursor(data)
	var id, model, deltaText, deltaRefusal string
	var sawText, sawRefusal bool
	type toolDelta struct {
		index int
		id    string
		name  string
		args  string
	}
	var toolDeltas []toolDelta
	var finishStr string
	var finishSeen bool
	var usage *Usage
	var errEnv *ErrorEnvelope

	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "id":
			v, e := cur.ReadString()
			id = v
			return e
		case "model":
			v, e := cur.ReadString()
			model = v
			return e
		case "error":
			raw, e := cur.ReadRawValue()
			if e == nil {
				ev := decodeOpenAIError(502, raw)
				errEnv = &ev
			}
			return e
		case "usage":
			if cur.TryConsumeNull() {
				return nil
			}
			u, e := decodeOpenAIChatUsage(&cur)
			if e == nil {
				usage = &u
			}
			return e
		case "choices":
			return cur.ReadArray(func(idx int) error {
				if idx > 0 {
					return cur.SkipValue()
				}
				return cur.ReadObject(func(ck []byte) error {
					switch string(ck) {
					case "finish_reason":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						finishStr = v
						finishSeen = e == nil
						return e
					case "delta":
						return cur.ReadObject(func(dk []byte) error {
							switch string(dk) {
							case "content":
								if cur.TryConsumeNull() {
									return nil
								}
								v, e := cur.ReadString()
								deltaText = v
								sawText = true
								return e
							case "refusal":
								if cur.TryConsumeNull() {
									return nil
								}
								v, e := cur.ReadString()
								deltaRefusal = v
								sawRefusal = true
								return e
							case "tool_calls":
								return cur.ReadArray(func(_ int) error {
									var td toolDelta
									e := cur.ReadObject(func(tk []byte) error {
										switch string(tk) {
										case "index":
											v, er := cur.ReadInt()
											td.index = v
											return er
										case "id":
											v, er := cur.ReadString()
											td.id = v
											return er
										case "function":
											return cur.ReadObject(func(fk []byte) error {
												switch string(fk) {
												case "name":
													v, er := cur.ReadString()
													td.name = v
													return er
												case "arguments":
													v, er := cur.ReadString()
													td.args = v
													return er
												default:
													return cur.SkipValue()
												}
											})
										default:
											return cur.SkipValue()
										}
									})
									if e == nil {
										toolDeltas = append(toolDeltas, td)
									}
									return e
								})
							default:
								return cur.SkipValue()
							}
						})
					default:
						return cur.SkipValue()
					}
				})
			})
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return NewProtocolViolationError(fmt.Sprintf("parse openai_chat SSE chunk: %v", err))
	}

	if errEnv != nil {
		r.completed = true
		return emit(StreamEvent{Kind: EventError, Error: errEnv})
	}
	if !r.started {
		r.started = true
		if err := emit(StreamEvent{Kind: EventMessageStart, ResponseID: id, Model: model}); err != nil {
			return err
		}
	}

	if sawText && deltaText != "" {
		if !r.textBlockOpen {
			r.textBlockIdx = r.nextBlockIdx
			r.nextBlockIdx++
			r.textBlockOpen = true
			if err := emit(StreamEvent{Kind: EventContentBlockStart, BlockIndex: r.textBlockIdx, BlockType: ContentText}); err != nil {
				return err
			}
		}
		if err := emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: r.textBlockIdx, BlockType: ContentText, TextDelta: deltaText}); err != nil {
			return err
		}
	}
	if sawRefusal && deltaRefusal != "" {
		if !r.textBlockOpen {
			r.textBlockIdx = r.nextBlockIdx
			r.nextBlockIdx++
			r.textBlockOpen = true
			if err := emit(StreamEvent{Kind: EventContentBlockStart, BlockIndex: r.textBlockIdx, BlockType: ContentRefusal}); err != nil {
				return err
			}
		}
		if err := emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: r.textBlockIdx, BlockType: ContentRefusal, TextDelta: deltaRefusal}); err != nil {
			return err
		}
	}
	for _, td := range toolDeltas {
		if r.textBlockOpen {
			if err := emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: r.textBlockIdx}); err != nil {
				return err
			}
			r.textBlockOpen = false
		}
		bIdx, exists := r.toolBlocks[td.index]
		if !exists {
			bIdx = r.nextBlockIdx
			r.nextBlockIdx++
			r.toolBlocks[td.index] = bIdx
			if err := emit(StreamEvent{
				Kind:       EventContentBlockStart,
				BlockIndex: bIdx,
				BlockType:  ContentToolCall,
				ToolCallID: td.id,
				ToolName:   td.name,
			}); err != nil {
				return err
			}
		}
		if td.args != "" {
			if err := emit(StreamEvent{
				Kind:         EventToolInputDelta,
				BlockIndex:   bIdx,
				ToolCallID:   td.id,
				ToolName:     td.name,
				ToolArgsJSON: td.args,
			}); err != nil {
				return err
			}
		}
	}
	if finishSeen {
		fr, err := parseChatFinishReason(finishStr)
		if err != nil {
			return err
		}
		r.pendingFinish = &fr
	}
	if usage != nil {
		if err := emit(StreamEvent{Kind: EventUsage, Usage: usage}); err != nil {
			return err
		}
	}
	return nil
}
