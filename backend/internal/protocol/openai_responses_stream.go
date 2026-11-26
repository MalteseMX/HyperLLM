package protocol

import (
	"fmt"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

type openAIResponsesStreamReader struct {
	sse              *SseDecoder
	blockSeq         int
	itemToIdx        map[string]int
	partToIdx        map[string]int
	partTypes        map[string]ContentType
	annotationCounts map[string]int
	messagePhases    map[string]string
	hasTools         bool
	completed        bool
}

func newOpenAIResponsesStreamReader() *openAIResponsesStreamReader {
	return &openAIResponsesStreamReader{
		sse:              NewSseDecoder(),
		itemToIdx:        make(map[string]int),
		partToIdx:        make(map[string]int),
		partTypes:        make(map[string]ContentType),
		annotationCounts: make(map[string]int),
		messagePhases:    make(map[string]string),
	}
}

func (r *openAIResponsesStreamReader) Feed(chunk []byte, emit func(StreamEvent) error) error {
	return r.sse.Feed(chunk, func(event, data []byte) error {
		return r.handleEvent(string(event), data, emit)
	})
}

func (r *openAIResponsesStreamReader) Finish(emit func(StreamEvent) error) error {
	if err := r.sse.Finish(); err != nil {
		return err
	}
	if !r.completed {
		return NewProtocolViolationError("openai_responses SSE stream ended without a terminal event")
	}
	return nil
}

func (r *openAIResponsesStreamReader) handleEvent(eventName string, data []byte, emit func(StreamEvent) error) error {
	if string(data) == "[DONE]" {
		return nil
	}
	if r.completed {
		return NewProtocolViolationError("openai_responses emitted an event after termination")
	}
	cur := jsonx.NewCursor(data)
	switch eventName {
	case "response.created":
		var respID, model string
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "response" {
				return cur.ReadObject(func(rk []byte) error {
					switch string(rk) {
					case "id":
						v, e := cur.ReadString()
						respID = v
						return e
					case "model":
						v, e := cur.ReadString()
						model = v
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.created: %v", err))
		}
		return emit(StreamEvent{Kind: EventResponseStart, ResponseID: respID, Model: model})

	case "response.output_item.added":
		var itemType, itemID, callID, name, status, encContent, phase string
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "item" {
				return cur.ReadObject(func(ik []byte) error {
					switch string(ik) {
					case "type":
						v, e := cur.ReadString()
						itemType = v
						return e
					case "id":
						v, e := cur.ReadString()
						itemID = v
						return e
					case "call_id":
						v, e := cur.ReadString()
						callID = v
						return e
					case "name":
						v, e := cur.ReadString()
						name = v
						return e
					case "status":
						v, e := cur.ReadString()
						status = v
						return e
					case "phase":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						phase = v
						return e
					case "encrypted_content":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						encContent = v
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.output_item.added: %v", err))
		}
		switch itemType {
		case "function_call":
			r.hasTools = true
			bIdx := r.blockSeq
			r.blockSeq++
			r.itemToIdx[itemID] = bIdx
			return emit(StreamEvent{
				Kind:       EventContentBlockStart,
				BlockIndex: bIdx,
				BlockType:  ContentToolCall,
				ToolCallID: callID,
				ToolName:   name,
			})
		case "reasoning":
			bIdx := r.blockSeq
			r.blockSeq++
			r.itemToIdx[itemID] = bIdx
			return emit(StreamEvent{
				Kind:       EventContentBlockStart,
				BlockIndex: bIdx,
				BlockType:  ContentThinking,
				Replay: ThinkingReplay{
					Source:           ThinkingSourceOpenAIResponses,
					ID:               itemID,
					Status:           status,
					EncryptedContent: encContent,
				},
			})
		case "message":
			if phase != "" {
				r.messagePhases[itemID] = phase
			}
		}
		return nil

	case "response.content_part.added":
		var itemID, partType string
		var contentIdx int
		var annotations []byte
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				return e
			case "part":
				return cur.ReadObject(func(pk []byte) error {
					switch string(pk) {
					case "type":
						v, e := cur.ReadString()
						partType = v
						return e
					case "annotations":
						if cur.TryConsumeNull() {
							return NewProtocolViolationError("response.content_part.added annotations must be an array")
						}
						raw, e := cur.ReadRawValue()
						if e != nil {
							return e
						}
						if e := validateResponsesAnnotationArray(raw); e != nil {
							return e
						}
						annotations = raw
						return nil
					default:
						return cur.SkipValue()
					}
				})
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse content_part.added: %v", err))
		}
		bType := ContentText
		if partType == "refusal" {
			bType = ContentRefusal
		}
		bIdx := r.blockSeq
		r.blockSeq++
		r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)] = bIdx
		partKey := fmt.Sprintf("%s:%d", itemID, contentIdx)
		if partType != "output_text" && partType != "refusal" {
			return NewProtocolViolationError("response.content_part.added has an unsupported part type")
		}
		if partType == "refusal" && len(annotations) > 0 {
			return NewProtocolViolationError("response.content_part.added attached annotations to a refusal part")
		}
		r.partTypes[partKey] = bType
		if err := emit(StreamEvent{Kind: EventContentBlockStart, BlockIndex: bIdx, BlockType: bType, OpenAIResponsesPhase: r.messagePhases[itemID]}); err != nil {
			return err
		}
		annotationValues, err := responsesAnnotationValues(annotations)
		if err != nil {
			return err
		}
		r.annotationCounts[partKey] = len(annotationValues)
		for index, annotation := range annotationValues {
			if err := emit(StreamEvent{Kind: EventResponsesAnnotation, BlockIndex: bIdx, Annotation: annotation, AnnotationIndex: index}); err != nil {
				return err
			}
		}
		return nil

	case "response.output_text.annotation.added":
		var itemID string
		var outputIdx, contentIdx, annotationIdx int
		var annotation []byte
		annotationSeen := false
		outputIndexSeen := false
		contentIndexSeen := false
		annotationIndexSeen := false
		itemIDSeen := false
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				itemIDSeen = e == nil
				return e
			case "output_index":
				v, e := cur.ReadInt()
				outputIdx = v
				outputIndexSeen = e == nil
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				contentIndexSeen = e == nil
				return e
			case "annotation_index":
				v, e := cur.ReadInt()
				annotationIdx = v
				annotationIndexSeen = e == nil
				return e
			case "annotation":
				v, e := cur.ReadRawValue()
				annotation = v
				annotationSeen = e == nil
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse output_text.annotation.added: %v", err))
		}
		if !itemIDSeen || itemID == "" || !outputIndexSeen || outputIdx < 0 || !contentIndexSeen || contentIdx < 0 || !annotationIndexSeen || annotationIdx < 0 || !annotationSeen {
			return NewProtocolViolationError("response.output_text.annotation.added is missing a required field")
		}
		annotation, err := validateResponsesAnnotationValue(annotation)
		if err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse output_text.annotation.added annotation: %v", err))
		}
		partKey := fmt.Sprintf("%s:%d", itemID, contentIdx)
		bIdx, ok := r.partToIdx[partKey]
		if !ok {
			return NewProtocolViolationError("response.output_text.annotation.added references an unknown content part")
		}
		if r.partTypes[partKey] != ContentText {
			return NewProtocolViolationError("response.output_text.annotation.added references a non-text content part")
		}
		if annotationIdx != r.annotationCounts[partKey] {
			return NewProtocolViolationError("response output text annotation indexes are not contiguous")
		}
		r.annotationCounts[partKey]++
		return emit(StreamEvent{Kind: EventResponsesAnnotation, BlockIndex: bIdx, Annotation: annotation, AnnotationIndex: annotationIdx})

	case "response.output_text.delta", "response.refusal.delta":
		var itemID, delta string
		var contentIdx int
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				return e
			case "delta":
				v, e := cur.ReadString()
				delta = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse text/refusal delta: %v", err))
		}
		bIdx, ok := r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)]
		if !ok {
			bIdx = r.blockSeq
			r.blockSeq++
			r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)] = bIdx
			bType := ContentText
			if eventName == "response.refusal.delta" {
				bType = ContentRefusal
			}
			if err := emit(StreamEvent{Kind: EventContentBlockStart, BlockIndex: bIdx, BlockType: bType}); err != nil {
				return err
			}
		}
		bType := ContentText
		if eventName == "response.refusal.delta" {
			bType = ContentRefusal
		}
		return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: bIdx, BlockType: bType, TextDelta: delta})

	case "response.content_part.done":
		var itemID string
		var contentIdx int
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "content_index":
				v, e := cur.ReadInt()
				contentIdx = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse content_part.done: %v", err))
		}
		if bIdx, ok := r.partToIdx[fmt.Sprintf("%s:%d", itemID, contentIdx)]; ok {
			return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: bIdx})
		}
		return nil

	case "response.function_call_arguments.delta":
		var itemID, delta string
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "delta":
				v, e := cur.ReadString()
				delta = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse function_call_arguments.delta: %v", err))
		}
		bIdx := r.itemToIdx[itemID]
		return emit(StreamEvent{Kind: EventToolInputDelta, BlockIndex: bIdx, ToolArgsJSON: delta})

	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		var itemID, delta string
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "item_id":
				v, e := cur.ReadString()
				itemID = v
				return e
			case "delta":
				v, e := cur.ReadString()
				delta = v
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse reasoning delta: %v", err))
		}
		bIdx := r.itemToIdx[itemID]
		return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: bIdx, BlockType: ContentThinking, Thinking: delta})

	case "response.output_item.done":
		var rawItem []byte
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "item" {
				v, e := cur.ReadRawValue()
				rawItem = v
				return e
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse output_item.done: %v", err))
		}
		if len(rawItem) == 0 {
			return NewProtocolViolationError("response.output_item.done is missing item")
		}
		var msgs []Message
		sub := jsonx.NewCursor(rawItem)
		if err := decodeResponsesInputItem(&sub, &msgs); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.output_item.done item: %v", err))
		}
		if len(msgs) == 1 && len(msgs[0].Content) == 1 {
			blk := msgs[0].Content[0]
			switch blk.Type {
			case ContentThinking:
				bIdx := r.itemToIdx[blk.Replay.ID]
				if err := emit(StreamEvent{
					Kind:       EventThinkingBlockCompleted,
					BlockIndex: bIdx,
					BlockType:  ContentThinking,
					Replay:     blk.Replay,
				}); err != nil {
					return err
				}
				return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: bIdx})
			case ContentToolCall:
				var doneItemID string
				sub2 := jsonx.NewCursor(rawItem)
				_ = sub2.ReadObject(func(ik []byte) error {
					if string(ik) == "id" {
						v, e := sub2.ReadString()
						doneItemID = v
						return e
					}
					return sub2.SkipValue()
				})
				if bIdx, ok := r.itemToIdx[doneItemID]; ok {
					return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: bIdx})
				}
			}
		}
		return nil

	case "response.completed", "response.incomplete":
		var respID string
		var usage *Usage
		var incompleteDetails []byte
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "response" {
				return cur.ReadObject(func(rk []byte) error {
					switch string(rk) {
					case "id":
						v, e := cur.ReadString()
						respID = v
						return e
					case "usage":
						if cur.TryConsumeNull() {
							return nil
						}
						u, e := decodeResponsesUsage(&cur)
						if e == nil {
							usage = &u
						}
						return e
					case "incomplete_details":
						raw, e := cur.ReadRawValue()
						incompleteDetails = raw
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response terminal event: %v", err))
		}
		if usage != nil {
			if err := emit(StreamEvent{Kind: EventUsage, Usage: usage}); err != nil {
				return err
			}
		}
		fr := FinishStop
		if eventName == "response.incomplete" {
			fr = FinishLength
			details, err := parseOpenAIResponsesIncompleteDetails(incompleteDetails)
			if err != nil {
				return NewProtocolViolationError(fmt.Sprintf("parse response.incomplete incomplete_details: %v", err))
			}
			if details.hasReason && details.reason == "content_filter" {
				fr = FinishContentFilter
			}
		} else if details, err := parseOpenAIResponsesIncompleteDetails(incompleteDetails); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse response.completed incomplete_details: %v", err))
		} else if details.object {
			return NewProtocolViolationError("response.completed cannot contain incomplete_details")
		} else if r.hasTools {
			fr = FinishToolCalls
		}
		r.completed = true
		return emit(StreamEvent{Kind: EventResponseCompleted, ResponseID: respID, FinishReason: fr, OpenAIResponsesIncompleteDetails: incompleteDetails})

	case "response.failed":
		r.completed = true
		ev := decodeResponsesFailedError(502, data)
		return emit(StreamEvent{Kind: EventError, Error: &ev})

	case "error":
		r.completed = true
		ev := decodeOpenAIError(502, data)
		return emit(StreamEvent{Kind: EventError, Error: &ev})
	}
	return nil
}

func decodeResponsesFailedError(statusCode int, body []byte) ErrorEnvelope {
	var errorBody []byte
	cur := jsonx.NewCursor(body)
	_ = cur.ReadObject(func(key []byte) error {
		if string(key) != "response" {
			return cur.SkipValue()
		}
		return cur.ReadObject(func(responseKey []byte) error {
			if string(responseKey) != "error" {
				return cur.SkipValue()
			}
			raw, err := cur.ReadRawValue()
			errorBody = raw
			return err
		})
	})
	if errorBody == nil {
		return decodeOpenAIError(statusCode, body)
	}
	return decodeOpenAIError(statusCode, errorBody)
}
