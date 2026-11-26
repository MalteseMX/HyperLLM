package protocol

import (
	"fmt"
	"strconv"
	"strings"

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

type openAIResponsesStreamWriter struct {
	ctx          StreamWriteContext
	respID       string
	sentStart    bool
	outIdx       int
	openMsgIdx   int
	openMsgID    string
	openMsgPhase string
	contentSeq   int
	openParts    map[int]respStreamPart
	openTools    map[int]respStreamItem
	openThink    map[int]respStreamThink
	lastUsage    *Usage
	terminated   bool
	sequence     int
	items        []ResponsesOutputItem
}

type respStreamPart struct {
	msgOutIdx  int
	msgID      string
	contentIdx int
	partType   string
	text       *strings.Builder
}

type respStreamItem struct {
	outIdx int
	itemID string
	callID string
	name   string
	args   *strings.Builder
}

type respStreamThink struct {
	outIdx      int
	itemID      string
	replay      ThinkingReplay
	thinking    *strings.Builder
	finalReplay bool
}

func newOpenAIResponsesStreamWriter(ctx StreamWriteContext) *openAIResponsesStreamWriter {
	return &openAIResponsesStreamWriter{
		ctx:        ctx,
		openMsgIdx: -1,
		openParts:  make(map[int]respStreamPart),
		openTools:  make(map[int]respStreamItem),
		openThink:  make(map[int]respStreamThink),
	}
}

func (w *openAIResponsesStreamWriter) WriteEvent(ev StreamEvent, dst []byte) ([]byte, error) {
	if err := validateStreamCompletion(ProtocolOpenAIResponses, ev); err != nil {
		return nil, err
	}
	if err := validateCacheWriteBreakdown(ProtocolOpenAIResponses, ev.Usage); err != nil {
		return nil, err
	}
	if ev.ResponseID != "" && w.respID == "" {
		w.respID = ev.ResponseID
	}
	id := w.respID
	if id == "" {
		id = "resp_hyperllm"
	}

	switch ev.Kind {
	case EventResponseStart, EventMessageStart:
		if !w.sentStart {
			w.sentStart = true
			p := fmt.Sprintf(`{"type":"response.created","response":{"id":%s,"object":"response","model":%s,"status":"in_progress","output":[]}}`,
				string(jsonx.AppendEscapedJSONString(nil, id)),
				string(jsonx.AppendEscapedJSONString(nil, w.ctx.Model)))
			dst = w.appendFrame(dst, "response.created", []byte(p))
		}
	case EventContentBlockStart:
		switch ev.BlockType {
		case ContentText, ContentRefusal:
			if ev.OpenAIResponsesPhase != "" {
				w.openMsgPhase = ev.OpenAIResponsesPhase
			}
			if w.openMsgIdx < 0 {
				w.openMsgIdx = w.outIdx
				w.outIdx++
				w.openMsgID = fmt.Sprintf("msg_%d", w.openMsgIdx)
				w.contentSeq = 0
				w.items = append(w.items, ResponsesOutputItem{OutputIndex: w.openMsgIdx, Kind: ResponsesItemMessage, ItemID: w.openMsgID})
				phaseField := ""
				if w.openMsgPhase != "" {
					phaseField = fmt.Sprintf(`,"phase":%q`, w.openMsgPhase)
				}
				p := fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":{"type":"message","id":%q,"status":"in_progress","role":"assistant"%s,"content":[]}}`,
					w.openMsgIdx, w.openMsgID, phaseField)
				dst = w.appendFrame(dst, "response.output_item.added", []byte(p))
			}
			partType := "output_text"
			if ev.BlockType == ContentRefusal {
				partType = "refusal"
			}
			ci := w.contentSeq
			w.contentSeq++
			w.openParts[ev.BlockIndex] = respStreamPart{
				msgOutIdx:  w.openMsgIdx,
				msgID:      w.openMsgID,
				contentIdx: ci,
				partType:   partType,
				text:       &strings.Builder{},
			}
			w.items[w.openMsgIdx].Parts = append(w.items[w.openMsgIdx].Parts, ContentBlock{Type: ev.BlockType})
			var partJSON string
			if partType == "refusal" {
				partJSON = `{"type":"refusal","refusal":""}`
			} else {
				partJSON = `{"type":"output_text","text":"","annotations":[]}`
			}
			p := fmt.Sprintf(`{"type":"response.content_part.added","item_id":%q,"output_index":%d,"content_index":%d,"part":%s}`,
				w.openMsgID, w.openMsgIdx, ci, partJSON)
			dst = w.appendFrame(dst, "response.content_part.added", []byte(p))

		case ContentToolCall:
			dst = w.closeOpenMessageIfAny(dst)
			oi := w.outIdx
			w.outIdx++
			itemID := ev.ToolCallID
			if itemID == "" {
				itemID = fmt.Sprintf("fc_%d", oi)
			}
			w.openTools[ev.BlockIndex] = respStreamItem{
				outIdx: oi,
				itemID: itemID,
				callID: ev.ToolCallID,
				name:   ev.ToolName,
				args:   &strings.Builder{},
			}
			w.items = append(w.items, ResponsesOutputItem{OutputIndex: oi, Kind: ResponsesItemFunctionCall, ItemID: itemID,
				Block: ContentBlock{Type: ContentToolCall, ToolCallID: ev.ToolCallID, ToolName: ev.ToolName}})
			p := fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":{"type":"function_call","id":%s,"call_id":%s,"name":%s,"arguments":"","status":"in_progress"}}`,
				oi,
				string(jsonx.AppendEscapedJSONString(nil, itemID)),
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolCallID)),
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolName)))
			dst = w.appendFrame(dst, "response.output_item.added", []byte(p))

		case ContentThinking:
			if ev.Replay.Source == ThinkingSourceAnthropic {
				return nil, NewUnsupportedCapabilityError("Anthropic thinking replay cannot be represented in openai_responses")
			}
			dst = w.closeOpenMessageIfAny(dst)
			oi := w.outIdx
			w.outIdx++
			itemID := ev.Replay.ID
			if itemID == "" {
				itemID = fmt.Sprintf("rs_%d", oi)
			}
			w.openThink[ev.BlockIndex] = respStreamThink{
				outIdx:   oi,
				itemID:   itemID,
				replay:   ev.Replay,
				thinking: &strings.Builder{},
			}
			w.items = append(w.items, ResponsesOutputItem{OutputIndex: oi, Kind: ResponsesItemReasoning, ItemID: itemID,
				Block: ContentBlock{Type: ContentThinking, Replay: ev.Replay}})
			p := fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":{"type":"reasoning","id":%s,"status":"in_progress","summary":[]}}`,
				oi, string(jsonx.AppendEscapedJSONString(nil, itemID)))
			dst = w.appendFrame(dst, "response.output_item.added", []byte(p))
		}

	case EventContentBlockDelta:
		if ev.BlockType == ContentThinking {
			if st, ok := w.openThink[ev.BlockIndex]; ok {
				delta := ev.Thinking
				if delta == "" {
					delta = ev.TextDelta
				}
				st.thinking.WriteString(delta)
				w.openThink[ev.BlockIndex] = st
				p := fmt.Sprintf(`{"type":"response.reasoning_summary_text.delta","item_id":%s,"output_index":%d,"summary_index":0,"delta":%s}`,
					string(jsonx.AppendEscapedJSONString(nil, st.itemID)),
					st.outIdx,
					string(jsonx.AppendEscapedJSONString(nil, delta)))
				dst = w.appendFrame(dst, "response.reasoning_summary_text.delta", []byte(p))
			}
			break
		}
		if part, ok := w.openParts[ev.BlockIndex]; ok {
			part.text.WriteString(ev.TextDelta)
			evName := "response.output_text.delta"
			if part.partType == "refusal" {
				evName = "response.refusal.delta"
			}
			p := fmt.Sprintf(`{"type":%q,"item_id":%q,"output_index":%d,"content_index":%d,"delta":%s}`,
				evName, part.msgID, part.msgOutIdx, part.contentIdx,
				string(jsonx.AppendEscapedJSONString(nil, ev.TextDelta)))
			dst = w.appendFrame(dst, evName, []byte(p))
		}

	case EventCitationsDelta:
		return nil, NewUnsupportedCapabilityError("Anthropic streaming citations cannot be represented in openai_responses")

	case EventResponsesAnnotation:
		part, ok := w.openParts[ev.BlockIndex]
		if !ok || part.partType != "output_text" {
			return nil, NewProtocolViolationError("Responses annotation references an unknown output text part")
		}
		annotation, err := validateResponsesAnnotationValue(ev.Annotation)
		if err != nil {
			return nil, err
		}
		annotations := &w.items[part.msgOutIdx].Parts[part.contentIdx].OpenAIResponsesAnnotations
		index := responsesAnnotationCount(*annotations)
		if ev.AnnotationIndex != index {
			return nil, NewProtocolViolationError("Responses annotation indexes are not contiguous")
		}
		*annotations, err = appendResponsesAnnotation(*annotations, annotation)
		if err != nil {
			return nil, err
		}
		p := fmt.Appendf(nil, `{"type":"response.output_text.annotation.added","item_id":%s,"output_index":%d,"content_index":%d,"annotation_index":%d,"annotation":%s}`,
			jsonx.AppendEscapedJSONString(nil, part.msgID), part.msgOutIdx, part.contentIdx, index, annotation)
		dst = w.appendFrame(dst, "response.output_text.annotation.added", p)

	case EventToolInputDelta:
		if item, ok := w.openTools[ev.BlockIndex]; ok {
			item.args.WriteString(ev.ToolArgsJSON)
			p := fmt.Sprintf(`{"type":"response.function_call_arguments.delta","item_id":%s,"output_index":%d,"delta":%s}`,
				string(jsonx.AppendEscapedJSONString(nil, item.itemID)),
				item.outIdx,
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolArgsJSON)))
			dst = w.appendFrame(dst, "response.function_call_arguments.delta", []byte(p))
		}

	case EventThinkingBlockCompleted:
		if st, ok := w.openThink[ev.BlockIndex]; ok {
			st.replay = ev.Replay
			st.finalReplay = true
			w.openThink[ev.BlockIndex] = st
		}

	case EventContentBlockStop:
		if part, ok := w.openParts[ev.BlockIndex]; ok {
			text := part.text.String()
			w.items[part.msgOutIdx].Parts[part.contentIdx].Text = RawTextFromString(text)
			eventName, field := "response.output_text.done", "text"
			if part.partType == "refusal" {
				eventName, field = "response.refusal.done", "refusal"
			}
			p := fmt.Sprintf(`{"type":%q,"item_id":%q,"output_index":%d,"content_index":%d,%q:%s`,
				eventName, part.msgID, part.msgOutIdx, part.contentIdx, field, jsonx.AppendEscapedJSONString(nil, text))
			if part.partType == "output_text" {
				p += `,"logprobs":[]`
			}
			p += `}`
			dst = w.appendFrame(dst, eventName, []byte(p))
			partJSON := fmt.Sprintf(`{"type":%q,%q:%s}`, part.partType, field, jsonx.AppendEscapedJSONString(nil, text))
			if part.partType == "output_text" {
				annotations := w.items[part.msgOutIdx].Parts[part.contentIdx].OpenAIResponsesAnnotations
				if annotations == nil {
					annotations = []byte("[]")
				}
				partJSON = fmt.Sprintf(`{"type":"output_text","text":%s,"annotations":%s}`, jsonx.AppendEscapedJSONString(nil, text), annotations)
			}
			p = fmt.Sprintf(`{"type":"response.content_part.done","item_id":%q,"output_index":%d,"content_index":%d,"part":%s}`,
				part.msgID, part.msgOutIdx, part.contentIdx, partJSON)
			dst = w.appendFrame(dst, "response.content_part.done", []byte(p))
			delete(w.openParts, ev.BlockIndex)
		}
		if item, ok := w.openTools[ev.BlockIndex]; ok {
			arguments := item.args.String()
			w.items[item.outIdx].Block.Arguments = []byte(arguments)
			p := fmt.Sprintf(`{"type":"response.function_call_arguments.done","item_id":%s,"output_index":%d,"arguments":%s}`,
				jsonx.AppendEscapedJSONString(nil, item.itemID), item.outIdx, jsonx.AppendEscapedJSONString(nil, arguments))
			dst = w.appendFrame(dst, "response.function_call_arguments.done", []byte(p))
			p = fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`,
				item.outIdx, appendResponsesOutputItemJSON(nil, w.items[item.outIdx]))
			dst = w.appendFrame(dst, "response.output_item.done", []byte(p))
			delete(w.openTools, ev.BlockIndex)
		}
		if st, ok := w.openThink[ev.BlockIndex]; ok {
			if !st.finalReplay && st.replay.Summary == nil && st.thinking.Len() > 0 {
				st.replay.Summary = []string{st.thinking.String()}
			}
			if st.replay.Status == "" {
				st.replay.Status = "completed"
			}
			w.items[st.outIdx].Block = ContentBlock{Type: ContentThinking, Thinking: st.thinking.String(), Replay: st.replay}
			for i, text := range st.replay.Summary {
				p := fmt.Sprintf(`{"type":"response.reasoning_summary_text.done","item_id":%s,"output_index":%d,"summary_index":%d,"text":%s}`,
					jsonx.AppendEscapedJSONString(nil, st.itemID), st.outIdx, i, jsonx.AppendEscapedJSONString(nil, text))
				dst = w.appendFrame(dst, "response.reasoning_summary_text.done", []byte(p))
			}
			for i, text := range st.replay.Content {
				p := fmt.Sprintf(`{"type":"response.reasoning_text.done","item_id":%s,"output_index":%d,"content_index":%d,"text":%s}`,
					jsonx.AppendEscapedJSONString(nil, st.itemID), st.outIdx, i, jsonx.AppendEscapedJSONString(nil, text))
				dst = w.appendFrame(dst, "response.reasoning_text.done", []byte(p))
			}
			itemJSON := appendResponsesOutputItemJSON(nil, w.items[st.outIdx])
			p := fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`, st.outIdx, string(itemJSON))
			dst = w.appendFrame(dst, "response.output_item.done", []byte(p))
			delete(w.openThink, ev.BlockIndex)
		}

	case EventUsage:
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}

	case EventResponseCompleted:
		if err := validateAnthropicStopMetadataForOpenAI(ev.AnthropicStopReason, ev.AnthropicStopSequence, ev.AnthropicStopDetails); err != nil {
			return nil, err
		}
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}
		if !w.terminated {
			w.terminated = true
			dst = w.closeOpenMessageIfAny(dst)
			evName := "response.completed"
			status := "completed"
			incompleteDetails := ev.OpenAIResponsesIncompleteDetails
			if ev.FinishReason == FinishLength || ev.FinishReason == FinishContentFilter {
				evName = "response.incomplete"
				status = "incomplete"
				if ev.FinishReason == FinishContentFilter && len(incompleteDetails) == 0 {
					incompleteDetails = []byte(`{"reason":"content_filter"}`)
				}
			}
			var usageField string
			if w.lastUsage != nil {
				usageField = `,"usage":` + string(appendOpenAIResponsesUsage(nil, *w.lastUsage))
			}
			output := []byte{'['}
			for i, item := range w.items {
				if i > 0 {
					output = append(output, ',')
				}
				output = appendResponsesOutputItemJSON(output, item)
			}
			output = append(output, ']')
			incompleteField := ""
			if incompleteDetails != nil {
				incompleteField = `,"incomplete_details":` + string(incompleteDetails)
			}
			p := fmt.Sprintf(`{"type":%q,"response":{"id":%s,"object":"response","model":%s,"status":%q%s,"output":%s%s}}`,
				evName,
				string(jsonx.AppendEscapedJSONString(nil, id)),
				string(jsonx.AppendEscapedJSONString(nil, w.ctx.Model)),
				status,
				incompleteField,
				output,
				usageField)
			dst = w.appendFrame(dst, evName, []byte(p))
			dst = append(dst, FrameOpenAIDone...)
		}

	case EventError:
		if !w.terminated {
			w.terminated = true
			if ev.Error != nil {
				_, errJSON, encodeErr := EncodeError(ProtocolOpenAIResponses, *ev.Error, nil)
				if encodeErr != nil {
					return nil, encodeErr
				}
				dst = w.appendFrame(dst, "error", errJSON)
			}
			dst = append(dst, FrameOpenAIDone...)
		}
	}
	return dst, nil
}

func (w *openAIResponsesStreamWriter) closeOpenMessageIfAny(dst []byte) []byte {
	if w.openMsgIdx < 0 {
		return dst
	}
	p := fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`,
		w.openMsgIdx, appendResponsesOutputItemJSON(nil, w.items[w.openMsgIdx]))
	dst = w.appendFrame(dst, "response.output_item.done", []byte(p))
	w.openMsgIdx = -1
	w.openMsgID = ""
	w.openMsgPhase = ""
	w.contentSeq = 0
	return dst
}

func (w *openAIResponsesStreamWriter) appendFrame(dst []byte, event string, payload []byte) []byte {
	payload = append(payload[:len(payload)-1], `,"sequence_number":`...)
	payload = strconv.AppendInt(payload, int64(w.sequence), 10)
	payload = append(payload, '}')
	w.sequence++
	return AppendSSENamedFrame(dst, event, payload)
}
