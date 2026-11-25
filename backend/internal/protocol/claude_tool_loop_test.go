package protocol

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestClaudeMessagesToolLoopPreservesThinkingAndToolResults(t *testing.T) {
	body := []byte(`{"model":"claude-sonnet-4-5","max_tokens":1024,"thinking":{"type":"enabled","budget_tokens":256},"messages":[
{"role":"user","content":"inspect both files"},
{"role":"assistant","content":[
{"type":"thinking","thinking":"I should inspect both files.","signature":"sig_1"},
{"type":"text","text":"I will inspect both files."},
{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"a.go"}},
{"type":"tool_use","id":"toolu_2","name":"read_file","input":{"path":"b.go"}}
]},
{"role":"user","content":[
{"type":"tool_result","tool_use_id":"toolu_1","content":"contents of a.go"},
{"type":"tool_result","tool_use_id":"toolu_2","content":[{"type":"text","text":"contents of b.go"}]},
{"type":"text","text":"summarize"}
]},
{"role":"assistant","content":[
{"type":"thinking","thinking":"The files are available.","signature":"sig_2"},
{"type":"text","text":"Done."}
]}
]}`)

	req, err := DecodeRequest(ProtocolAnthropicMessages, body)
	if err != nil {
		t.Fatal(err)
	}
	if len(req.Messages) != 4 {
		t.Fatalf("decoded %d messages, want 4", len(req.Messages))
	}
	if got := req.Messages[1].Content[0].Replay.Signature; got != "sig_1" {
		t.Fatalf("first thinking signature changed: %q", got)
	}
	if got := req.Messages[1].Content[2].ToolCallID; got != "toolu_1" {
		t.Fatalf("first tool_use id changed: %q", got)
	}
	if got := req.Messages[2].Content[1].SubBlocks[0].Text.String(); got != "contents of b.go" {
		t.Fatalf("second tool result changed: %q", got)
	}
	if got := req.Messages[3].Content[0].Replay.Signature; got != "sig_2" {
		t.Fatalf("second thinking signature changed: %q", got)
	}

	replayed, err := EncodeRequest(ProtocolAnthropicMessages, req, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"signature":"sig_1"`, `"signature":"sig_2"`, `"tool_use_id":"toolu_1"`, `"tool_use_id":"toolu_2"`, `"path":"a.go"`, `"path":"b.go"`} {
		if !bytes.Contains(replayed, []byte(want)) {
			t.Fatalf("Messages replay dropped %s: %s", want, replayed)
		}
	}
	back, err := DecodeRequest(ProtocolAnthropicMessages, replayed)
	if err != nil {
		t.Fatal(err)
	}
	if back.Messages[1].Content[0].Replay.Signature != "sig_1" || back.Messages[3].Content[0].Replay.Signature != "sig_2" {
		t.Fatalf("thinking signatures lost on replay: %+v", back.Messages)
	}

	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeRequest(target, req, nil); !errors.Is(err, ErrInvalidRequest) && !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s accepted Anthropic thinking replay, err=%v", target, err)
		}
	}
}

func TestClaudeMessagesToolLoopSyncResponseAndRequiredFields(t *testing.T) {
	responseBody := []byte(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","content":[
{"type":"thinking","thinking":"I will call the tool.","signature":"sig_response"},
{"type":"tool_use","id":"toolu_1","name":"lookup","input":{"q":"weather"}}
],"stop_reason":"tool_use","stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":8}}`)
	resp, err := DecodeResponse(ProtocolAnthropicMessages, responseBody)
	if err != nil {
		t.Fatal(err)
	}
	if resp.FinishReason != FinishToolCalls || resp.Message.Content[0].Replay.Signature != "sig_response" {
		t.Fatalf("tool response changed: %+v", resp)
	}
	replayed, err := EncodeResponse(ProtocolAnthropicMessages, resp, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(replayed, []byte(`"signature":"sig_response"`)) || !bytes.Contains(replayed, []byte(`"stop_reason":"tool_use"`)) {
		t.Fatalf("sync response lost thinking signature or tool stop: %s", replayed)
	}

	invalid := []string{
		`{"model":"m","max_tokens":1,"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"x"}]}]}`,
		`{"model":"m","max_tokens":1,"messages":[{"role":"assistant","content":[{"type":"tool_use","name":"f","input":{}}]}]}`,
		`{"model":"m","max_tokens":1,"messages":[{"role":"user","content":[{"type":"tool_result","content":"x"}]}]}`,
	}
	for _, body := range invalid {
		if _, err := DecodeRequest(ProtocolAnthropicMessages, []byte(body)); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("invalid Messages block accepted: %s err=%v", body, err)
		}
	}
}

func FuzzClaudeThinkingSignature(f *testing.F) {
	f.Add("signature")
	f.Add("sig-中文-😀")
	f.Fuzz(func(t *testing.T, signature string) {
		signature = strings.ToValidUTF8(signature, "\uFFFD")
		body := []byte(`{"model":"m","max_tokens":32,"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"h","signature":` + string(jsonMarshalString(signature)) + `}]}]}`)
		req, err := DecodeRequest(ProtocolAnthropicMessages, body)
		if signature == "" {
			if !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("empty thinking signature accepted: %v", err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeRequest(ProtocolAnthropicMessages, req, nil)
		if err != nil {
			t.Fatal(err)
		}
		back, err := DecodeRequest(ProtocolAnthropicMessages, wire)
		if err != nil {
			t.Fatal(err)
		}
		if got := back.Messages[0].Content[0].Replay.Signature; got != signature {
			t.Fatalf("signature %q became %q", signature, got)
		}
	})
}
