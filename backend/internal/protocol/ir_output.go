package protocol

import "fmt"

type ResponsesOutputItemKind uint8

const (
	ResponsesItemReasoning ResponsesOutputItemKind = iota + 1
	ResponsesItemMessage
	ResponsesItemFunctionCall
)

type ResponsesOutputItem struct {
	OutputIndex int
	Kind        ResponsesOutputItemKind
	ItemID      string
	Phase       string         // OpenAI Responses assistant message phase, when supplied.
	Parts       []ContentBlock // For message: Text/Refusal parts in exact order
	Block       ContentBlock   // For reasoning or function_call
}

// ProjectResponsesOutputItems partitions assistant ContentBlocks into ordered OpenAI Responses
// top-level items using deterministic sequential IDs seeded with idPrefix.
func ProjectResponsesOutputItems(blocks []ContentBlock, idPrefix string) []ResponsesOutputItem {
	var items []ResponsesOutputItem
	openMsgIdx := -1
	seq := 0
	nextID := func(prefix string) string {
		seq++
		if idPrefix != "" {
			return fmt.Sprintf("%s%s_%d", prefix, idPrefix, seq)
		}
		return fmt.Sprintf("%s%d", prefix, seq)
	}

	for _, b := range blocks {
		switch b.Type {
		case ContentText, ContentRefusal:
			phase := b.OpenAIResponsesPhase
			if openMsgIdx < 0 || items[openMsgIdx].Phase != phase {
				openMsgIdx = len(items)
				items = append(items, ResponsesOutputItem{
					OutputIndex: len(items),
					Kind:        ResponsesItemMessage,
					ItemID:      nextID("msg_"),
					Phase:       phase,
					Parts:       []ContentBlock{b},
				})
			} else {
				items[openMsgIdx].Parts = append(items[openMsgIdx].Parts, b)
			}
		case ContentThinking:
			openMsgIdx = -1
			itemID := b.Replay.ID
			if itemID == "" {
				itemID = nextID("rs_")
			}
			items = append(items, ResponsesOutputItem{
				OutputIndex: len(items),
				Kind:        ResponsesItemReasoning,
				ItemID:      itemID,
				Block:       b,
			})
		case ContentToolCall:
			openMsgIdx = -1
			itemID := b.ToolCallID
			if itemID == "" {
				itemID = nextID("fc_")
			}
			items = append(items, ResponsesOutputItem{
				OutputIndex: len(items),
				Kind:        ResponsesItemFunctionCall,
				ItemID:      itemID,
				Block:       b,
			})
		}
	}
	return items
}

// Usage stores non-overlapping billing token buckets:
// InputTokens excludes CacheReadTokens and CacheWriteTokens;
// OutputTokens includes reasoning tokens (ReasoningTokens is informational only).
