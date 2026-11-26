package protocol

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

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
