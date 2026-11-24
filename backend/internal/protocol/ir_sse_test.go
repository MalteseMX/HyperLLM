package protocol

import (
	"errors"
	"strings"
	"testing"
)

func TestCapabilitiesMatrixAndIntersection(t *testing.T) {
	chatCaps, err := ResolveCapabilities(ProtocolOpenAIChat, []byte(`{"file":true,"hosted_web_search":true,"refusal":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if chatCaps.Has(CapFile) || chatCaps.Has(CapHostedWebSearch) || chatCaps.Has(CapRefusal) {
		t.Fatalf("unexpected openai_chat capabilities: %032b", chatCaps)
	}

	respCaps, err := ResolveCapabilities(ProtocolOpenAIResponses, []byte(`{"web_search":true,"thinking":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if respCaps.Has(CapHostedWebSearch) || respCaps.Has(CapThinking) || !respCaps.Has(CapFile) {
		t.Fatalf("unexpected openai_responses capabilities: %032b", respCaps)
	}

	req := &Request{
		Tools: []Tool{{Type: ToolWebSearch}},
	}
	if err := ValidateRequestCapabilities(req, chatCaps); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("expected ErrUnsupportedCapability, got %v", err)
	}
	if err := ValidateRequestCapabilities(req, respCaps); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("expected web_search to remain out of scope: %v", err)
	}
}

func TestMessageInvariantsGroupSplitAndProjection(t *testing.T) {
	if _, err := NewMessage(RoleUser, []ContentBlock{
		{Type: ContentText, Text: RawTextFromString("before")},
		{Type: ContentToolResult, ToolCallID: "t1"},
	}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected error placing tool_result after normal content, got %v", err)
	}

	grouped := GroupToolTurns([]Message{
		{Role: RoleAssistant, Content: []ContentBlock{{Type: ContentText, Text: RawTextFromString("a1")}}},
		{Role: RoleAssistant, Content: []ContentBlock{{Type: ContentToolCall, ToolCallID: "c1"}}},
		{Role: RoleTool, Content: []ContentBlock{{Type: ContentToolResult, ToolCallID: "c1"}}},
		{Role: RoleTool, Content: []ContentBlock{{Type: ContentToolResult, ToolCallID: "c2"}}},
		{Role: RoleUser, Content: []ContentBlock{{Type: ContentText, Text: RawTextFromString("continue")}}},
	})
	if len(grouped) != 2 || len(grouped[0].Content) != 2 || len(grouped[1].Content) != 3 || grouped[1].Role != RoleUser {
		t.Fatalf("unexpected grouped turns: %+v", grouped)
	}

	split := SplitToolResults(grouped[1])
	if len(split) != 3 || split[0].Role != RoleTool || split[1].Role != RoleTool || split[2].Role != RoleUser {
		t.Fatalf("unexpected split tool turns: %+v", split)
	}

	items := ProjectResponsesOutputItems([]ContentBlock{
		{Type: ContentThinking, Replay: ThinkingReplay{Source: ThinkingSourceOpenAIResponses, EncryptedContent: "enc"}},
		{Type: ContentText, Text: RawTextFromString("hello ")},
		{Type: ContentRefusal, Text: RawTextFromString("no")},
		{Type: ContentToolCall, ToolCallID: "call_1", ToolName: "fn"},
		{Type: ContentText, Text: RawTextFromString("tail")},
	}, "test")
	if len(items) != 4 || items[1].Kind != ResponsesItemMessage || len(items[1].Parts) != 2 || items[3].Kind != ResponsesItemMessage || items[3].OutputIndex != 3 {
		t.Fatalf("unexpected Responses output projection: %+v", items)
	}
}

func TestUsageNormalizationAndInstructionsConflict(t *testing.T) {
	u := NormalizeOpenAIUsage(1000, 200, 350, 0, 80)
	if u.InputTokens != 650 || u.CacheReadTokens != 350 || u.OpenAIPromptTotal() != 1000 || u.ReasoningTokens != 80 {
		t.Fatalf("unexpected usage normalization: %+v", u)
	}
	empty := ""
	req := &Request{Instructions: &empty, State: State{PreviousResponseID: "resp_1"}}
	if _, err := req.MessagesWithInstructions(); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected error on instructions + previous_response_id, got %v", err)
	}
}

func TestSseDecoderCrossChunkUTF8CRLFAndShrink(t *testing.T) {
	dec := NewSseDecoder()
	stream := "event: content_block_delta\r\ndata: {\"text\":\"中\r\n" +
		": keepalive comment\r" +
		"data: 文😀\"}\r\n\r\n" +
		"data: " + strings.Repeat("a", 70*1024) + "\n\n" +
		"data: small\n\n"

	type frame struct {
		event string
		data  string
	}
	var frames []frame
	// Feed 1 byte at a time to stress-test cross-chunk UTF-8, \r\n, multi-line data, and shrink cap.
	for i := 0; i < len(stream); i++ {
		if err := dec.Feed([]byte{stream[i]}, func(event, data []byte) error {
			frames = append(frames, frame{event: string(event), data: string(data)})
			return nil
		}); err != nil {
			t.Fatalf("byte %d failed: %v", i, err)
		}
	}
	if err := dec.Finish(); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 3 {
		t.Fatalf("frame count = %d, want 3 (%+v)", len(frames), frames)
	}
	if frames[0].event != "content_block_delta" || frames[0].data != "{\"text\":\"中\n文😀\"}" {
		t.Fatalf("unexpected frame 0: %+v", frames[0])
	}
	if frames[2].data != "small" || cap(dec.dataBuf) > MaxSSEBufferBytes {
		t.Fatalf("expected buffer shrink after >64KiB frame, got cap=%d frame=%+v", cap(dec.dataBuf), frames[2])
	}

	badDec := NewSseDecoder()
	if err := badDec.Feed([]byte("data: \xff\n\n"), func(_, _ []byte) error { return nil }); !errors.Is(err, ErrProtocolViolation) {
		t.Fatalf("expected invalid UTF-8 error, got %v", err)
	}
	truncDec := NewSseDecoder()
	if err := truncDec.Feed([]byte("data: \xe4\xb8"), func(_, _ []byte) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := truncDec.Finish(); !errors.Is(err, ErrProtocolViolation) {
		t.Fatalf("expected truncated UTF-8 error on Finish, got %v", err)
	}
}
