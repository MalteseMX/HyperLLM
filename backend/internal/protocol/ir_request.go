package protocol

type ToolType uint8

const (
	ToolFunction ToolType = iota + 1
	ToolWebSearch
	ToolFileSearch
	ToolComputerUse
	ToolCodeInterpreter
)

type Tool struct {
	Type             ToolType
	Name             string
	Description      string
	Parameters       []byte // Validated JSON object bytes for ToolFunction
	Strict           *bool
	AnthropicOptions *AnthropicToolOptions
	RawConfig        []byte // Optional raw JSON payload for hosted built-in tools
}

type AnthropicToolOptions struct {
	CacheControl        []byte
	InputExamples       []byte
	EagerInputStreaming []byte
}

type ToolChoiceMode uint8

const (
	ToolChoiceUnset ToolChoiceMode = iota
	ToolChoiceAuto
	ToolChoiceNone
	ToolChoiceRequired
	ToolChoiceTool
)

type ToolChoice struct {
	Mode ToolChoiceMode
	Name string
}

type AnthropicRequestOptions struct {
	CacheControl []byte
	Thinking     []byte
	Metadata     []byte
	OutputConfig []byte
}

type OpenAIResponsesRequestOptions struct {
	Include              []byte
	Reasoning            []byte
	Text                 []byte
	ServiceTier          []byte
	PromptCacheKey       []byte
	PromptCacheOptions   []byte
	ClientMetadata       []byte
	StreamOptions        []byte
	Metadata             []byte
	SafetyIdentifier     []byte
	PromptCacheRetention []byte
	Truncation           []byte
}

type State struct {
	PreviousResponseID string
	Store              *bool
	Background         *bool
}

type Request struct {
	Model                  string
	Messages               []Message
	Instructions           *string // nil = omitted; non-nil preserves explicit empty string ""
	Stream                 bool
	IncludeUsage           bool
	MaxTokens              *int
	Temperature            *float64
	TopP                   *float64
	Stop                   []string
	Tools                  []Tool
	ToolChoice             ToolChoice
	ParallelToolCalls      *bool
	AnthropicOptions       *AnthropicRequestOptions
	OpenAIResponsesOptions *OpenAIResponsesRequestOptions
	State                  State
}

// MessagesWithInstructions projects Request.Instructions to a leading RoleSystem
// message when converting to stateless targets (openai_chat, anthropic_messages).
func (r *Request) MessagesWithInstructions() ([]Message, error) {
	if r.Instructions != nil && r.State.PreviousResponseID != "" {
		return nil, NewInvalidRequestError("instructions cannot be combined with previous_response_id on stateless target protocol", "instructions")
	}
	if r.Instructions == nil {
		return r.Messages, nil
	}
	out := make([]Message, 0, len(r.Messages)+1)
	out = append(out, Message{
		Role: RoleSystem,
		Content: []ContentBlock{{
			Type: ContentText,
			Text: RawTextFromString(*r.Instructions),
		}},
	})
	out = append(out, r.Messages...)
	return out, nil
}

// GroupToolTurns coalesces adjacent RoleAssistant messages and folds contiguous RoleTool
// results (plus one immediately following pure non-tool-result RoleUser message) into
// unified Anthropic-style alternating User/Assistant turns without crossing boundaries.
func GroupToolTurns(msgs []Message) []Message {
	if len(msgs) == 0 {
		return nil
	}
	out := make([]Message, 0, len(msgs))
	for i := 0; i < len(msgs); i++ {
		m := msgs[i]
		if m.Role == RoleAssistant {
			if len(out) > 0 && out[len(out)-1].Role == RoleAssistant {
				combined := make([]ContentBlock, 0, len(out[len(out)-1].Content)+len(m.Content))
				combined = append(combined, out[len(out)-1].Content...)
				combined = append(combined, m.Content...)
				out[len(out)-1].Content = combined
				continue
			}
			out = append(out, m)
			continue
		}

		if m.Role == RoleTool {
			blocks := make([]ContentBlock, 0, len(m.Content))
			blocks = append(blocks, m.Content...)
			j := i + 1
			for j < len(msgs) && msgs[j].Role == RoleTool {
				blocks = append(blocks, msgs[j].Content...)
				j++
			}
			if j < len(msgs) && msgs[j].Role == RoleUser && !hasToolResultBlock(msgs[j]) {
				blocks = append(blocks, msgs[j].Content...)
				j++
			}
			out = append(out, Message{Role: RoleUser, Content: blocks})
			i = j - 1
			continue
		}

		out = append(out, m)
	}
	return out
}

func hasToolResultBlock(m Message) bool {
	for _, b := range m.Content {
		if b.Type == ContentToolResult {
			return true
		}
	}
	return false
}

// SplitToolResults expands a RoleTool (with multiple results) or mixed RoleUser message
// into single-result RoleTool messages followed by any trailing normal RoleUser blocks.
func SplitToolResults(msg Message) []Message {
	if msg.Role != RoleTool && msg.Role != RoleUser {
		return []Message{msg}
	}
	var out []Message
	var trailing []ContentBlock
	for _, b := range msg.Content {
		if b.Type == ContentToolResult {
			out = append(out, Message{
				Role:    RoleTool,
				Content: []ContentBlock{b},
			})
		} else {
			trailing = append(trailing, b)
		}
	}
	if len(trailing) > 0 {
		out = append(out, Message{
			Role:    RoleUser,
			Content: trailing,
		})
	}
	if len(out) == 0 {
		return []Message{msg}
	}
	return out
}

// ResponsesOutputItem models one top-level item in OpenAI Responses output arrays,
// preserving interleaved text/refusal/reasoning/tool-call order identically for sync and stream writers.
