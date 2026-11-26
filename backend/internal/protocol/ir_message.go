package protocol

import "github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"

type RawText = jsonx.RawText

func RawTextFromValidatedSlice(escapedInner []byte) RawText {
	return jsonx.RawTextFromValidatedSlice(escapedInner)
}

func RawTextFromString(s string) RawText {
	return jsonx.RawTextFromString(s)
}

type Role uint8

const (
	RoleSystem Role = iota + 1
	RoleDeveloper
	RoleUser
	RoleAssistant
	RoleTool
)

type ContentType uint8

const (
	ContentText ContentType = iota + 1
	ContentImage
	ContentFile
	ContentToolCall
	ContentToolResult
	ContentThinking
	ContentRefusal
)

type MediaKind uint8

const (
	MediaURL MediaKind = iota + 1
	MediaBase64
)

type MediaSource struct {
	Kind     MediaKind
	URL      string
	MIMEType string
	Data     string
}

// ThinkingSource isolates provider-specific reasoning replay structures.
type ThinkingSource uint8

const (
	ThinkingSourceNone ThinkingSource = iota
	ThinkingSourceAnthropic
	ThinkingSourceOpenAIResponses
)

// ThinkingReplay stores opaque provider-specific verification metadata for reasoning replay.
type ThinkingReplay struct {
	Source           ThinkingSource
	Signature        string   // Anthropic
	ID               string   // OpenAI Responses reasoning item id
	Summary          []string // OpenAI Responses summary text segments
	Content          []string // OpenAI Responses raw reasoning content (nil = omitted)
	EncryptedContent string   // OpenAI Responses encrypted replay token
	Status           string   // "", "in_progress", "completed", "incomplete"
	Redacted         bool     // Anthropic opaque redacted_thinking block
	RedactedData     string   // Opaque Anthropic replay value, pass through unchanged
}

// ContentBlock uses a flat tagged struct to minimize heap boxing allocations on hot paths.
type ContentBlock struct {
	Type                       ContentType
	Text                       RawText        // ContentText, ContentRefusal
	Media                      MediaSource    // ContentImage, ContentFile
	Detail                     string         // ContentImage ("auto"/"low"/"high")
	Filename                   string         // ContentFile
	ToolCallID                 string         // ContentToolCall, ContentToolResult
	ToolName                   string         // ContentToolCall
	Arguments                  []byte         // ContentToolCall argument string bytes, object-validated for Anthropic input
	SubBlocks                  []ContentBlock // ContentToolResult (TEXT / IMAGE / FILE only)
	IsError                    bool           // ContentToolResult
	Thinking                   string         // ContentThinking human-readable text
	Replay                     ThinkingReplay // ContentThinking replay metadata
	AnthropicCacheControl      []byte         // Optional Anthropic content-block cache breakpoint
	AnthropicCitations         []byte         // Optional Anthropic text-block citation array
	OpenAIResponsesAnnotations []byte         // Optional OpenAI Responses output-text annotation array
	OpenAIResponsesPhase       string         // Optional Responses assistant message phase.
}

type Message struct {
	Role    Role
	Content []ContentBlock
	// OpenAIResponsesPhase labels assistant output history as commentary or final_answer.
	// It is preserved only by the OpenAI Responses protocol.
	OpenAIResponsesPhase string
}

// NewMessage enforces canonical message composition invariants:
// - RoleTool must be non-empty and contain only ContentToolResult blocks.
// - RoleUser may have zero or more ContentToolResult blocks BEFORE normal blocks, never after.
// - No other role may contain ContentToolResult blocks.
func NewMessage(role Role, content []ContentBlock) (Message, error) {
	switch role {
	case RoleTool:
		if len(content) == 0 {
			return Message{}, NewInvalidRequestError("tool message must not be empty", "messages")
		}
		for _, b := range content {
			if b.Type != ContentToolResult {
				return Message{}, NewInvalidRequestError("tool message may only contain tool_result blocks", "messages")
			}
			if err := validateToolResultSubBlocks(b); err != nil {
				return Message{}, err
			}
		}
	case RoleUser:
		seenNormal := false
		for _, b := range content {
			if b.Type == ContentToolResult {
				if seenNormal {
					return Message{}, NewInvalidRequestError("user message must not place tool_result after normal content blocks", "messages")
				}
				if err := validateToolResultSubBlocks(b); err != nil {
					return Message{}, err
				}
			} else {
				seenNormal = true
			}
		}
	case RoleSystem, RoleDeveloper, RoleAssistant:
		for _, b := range content {
			if b.Type == ContentToolResult {
				return Message{}, NewInvalidRequestError("non-user/non-tool message must not contain tool_result", "messages")
			}
		}
	default:
		return Message{}, NewInvalidRequestError("invalid message role", "messages")
	}

	return Message{Role: role, Content: content}, nil
}

func validateToolResultSubBlocks(b ContentBlock) error {
	for _, sub := range b.SubBlocks {
		switch sub.Type {
		case ContentText, ContentImage, ContentFile:
		default:
			return NewInvalidRequestError("tool_result sub-blocks may only contain text, image, or file", "tool_result")
		}
	}
	return nil
}
