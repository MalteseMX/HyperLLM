package protocol

import "strings"

type StreamEventValidator struct {
	usageCount int
	terminal   bool
}

func (v *StreamEventValidator) Accept(ev StreamEvent) error {
	if v.terminal {
		return NewProtocolViolationError("upstream emitted stream event after terminal event")
	}
	switch ev.Kind {
	case EventUsage:
		v.usageCount++
		if v.usageCount > 1 {
			return NewProtocolViolationError("upstream emitted multiple usage events in single stream")
		}
	case EventResponseCompleted, EventError:
		v.terminal = true
	}
	return nil
}

func (v *StreamEventValidator) CheckFinished() error {
	if !v.terminal {
		return NewProtocolViolationError("upstream SSE stream terminated without completion or error event")
	}
	return nil
}

// AssembledToolCall stores a complete tool call reassembled from streaming events.
type AssembledToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// AssembledResponse captures normalized text, thinking, tool calls, finish reason,
// and final usage directly during streaming for archive and billing without holding raw SSE frames.
type AssembledResponse struct {
	Text         string
	Thinking     string
	ToolCalls    []AssembledToolCall
	FinishReason string
	Truncated    bool
	Error        *string
	Usage        *Usage
}

type StreamResponseAssembler struct {
	text       strings.Builder
	thinking   strings.Builder
	toolByIdx  map[int]*assembledToolState
	toolOrder  []int
	finish     string
	errMsg     *string
	usage      *Usage
	terminated bool
}

type assembledToolState struct {
	id   string
	name string
	args strings.Builder
}

func NewStreamResponseAssembler() *StreamResponseAssembler {
	return &StreamResponseAssembler{
		toolByIdx: make(map[int]*assembledToolState),
	}
}

func (a *StreamResponseAssembler) Observe(ev StreamEvent) {
	switch ev.Kind {
	case EventContentBlockStart:
		if ev.BlockType == ContentToolCall {
			st := &assembledToolState{
				id:   ev.ToolCallID,
				name: ev.ToolName,
			}
			a.toolByIdx[ev.BlockIndex] = st
			a.toolOrder = append(a.toolOrder, ev.BlockIndex)
		}
	case EventContentBlockDelta:
		switch ev.BlockType {
		case ContentThinking:
			if ev.Thinking != "" {
				a.thinking.WriteString(ev.Thinking)
			} else if ev.TextDelta != "" {
				a.thinking.WriteString(ev.TextDelta)
			}
		case ContentText, ContentRefusal:
			if ev.TextDelta != "" {
				a.text.WriteString(ev.TextDelta)
			}
		}
	case EventToolInputDelta:
		st := a.toolByIdx[ev.BlockIndex]
		if st == nil {
			st = &assembledToolState{id: ev.ToolCallID, name: ev.ToolName}
			a.toolByIdx[ev.BlockIndex] = st
			a.toolOrder = append(a.toolOrder, ev.BlockIndex)
		}
		if st.id == "" && ev.ToolCallID != "" {
			st.id = ev.ToolCallID
		}
		if st.name == "" && ev.ToolName != "" {
			st.name = ev.ToolName
		}
		st.args.WriteString(ev.ToolArgsJSON)
	case EventThinkingBlockCompleted:
		if a.thinking.Len() == 0 && len(ev.Replay.Summary) > 0 {
			for _, part := range ev.Replay.Summary {
				a.thinking.WriteString(part)
			}
		}
	case EventUsage:
		if ev.Usage != nil {
			u := *ev.Usage
			a.usage = &u
		}
	case EventResponseCompleted:
		if ev.FinishReason != "" {
			a.finish = string(ev.FinishReason)
		}
		if ev.Usage != nil {
			u := *ev.Usage
			a.usage = &u
		}
		a.terminated = true
	case EventError:
		if ev.Error != nil {
			msg := ev.Error.Message
			a.errMsg = &msg
		}
		a.finish = string(FinishError)
		a.terminated = true
	}
}

func (a *StreamResponseAssembler) Finalize(truncated bool) AssembledResponse {
	calls := make([]AssembledToolCall, 0, len(a.toolOrder))
	for _, idx := range a.toolOrder {
		st := a.toolByIdx[idx]
		if st == nil {
			continue
		}
		calls = append(calls, AssembledToolCall{
			ID:        st.id,
			Name:      st.name,
			Arguments: st.args.String(),
		})
	}
	finish := a.finish
	if finish == "" && truncated {
		finish = "client_disconnected"
	}
	return AssembledResponse{
		Text:         a.text.String(),
		Thinking:     a.thinking.String(),
		ToolCalls:    calls,
		FinishReason: finish,
		Truncated:    truncated || !a.terminated,
		Error:        a.errMsg,
		Usage:        a.usage,
	}
}
