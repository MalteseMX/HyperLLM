package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

var allProtocols = []Protocol{
	ProtocolOpenAIChat,
	ProtocolOpenAIResponses,
	ProtocolAnthropicMessages,
}

func TestMatrixAll9RequestAndSyncResponseCombinations(t *testing.T) {
	inboundFixtures := map[Protocol][]byte{
		ProtocolOpenAIChat: []byte(`{
			"model":"gpt-5",
			"stream":false,
			"messages":[
				{"role":"system","content":"be helpful"},
				{"role":"user","content":"weather in Tokyo and Paris?"},
				{"role":"assistant","content":null,"tool_calls":[
					{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Tokyo\"}"}},
					{"id":"call_2","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Paris\"}"}}
				]},
				{"role":"tool","tool_call_id":"call_1","content":"sunny"},
				{"role":"tool","tool_call_id":"call_2","content":"rainy"},
				{"role":"user","content":"summarize"}
			],
			"tools":[{"type":"function","function":{"name":"get_weather","description":"Get weather","parameters":{"type":"object"}}}],
			"tool_choice":"auto"
		}`),
		ProtocolOpenAIResponses: []byte(`{
			"model":"gpt-5",
			"instructions":"be helpful",
			"stream":false,
			"input":[
				{"type":"message","role":"user","content":"weather in Tokyo and Paris?"},
				{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"Tokyo\"}"},
				{"type":"function_call","call_id":"call_2","name":"get_weather","arguments":"{\"city\":\"Paris\"}"},
				{"type":"function_call_output","call_id":"call_1","output":"sunny"},
				{"type":"function_call_output","call_id":"call_2","output":"rainy"},
				{"type":"message","role":"user","content":"summarize"}
			],
			"tools":[{"type":"function","name":"get_weather","description":"Get weather","parameters":{"type":"object"}}],
			"tool_choice":"auto"
		}`),
		ProtocolAnthropicMessages: []byte(`{
			"model":"claude-sonnet-4-5",
			"system":"be helpful",
			"max_tokens":1024,
			"messages":[
				{"role":"user","content":[{"type":"text","text":"weather in Tokyo and Paris?"}]},
				{"role":"assistant","content":[
					{"type":"tool_use","id":"call_1","name":"get_weather","input":{"city":"Tokyo"}},
					{"type":"tool_use","id":"call_2","name":"get_weather","input":{"city":"Paris"}}
				]},
				{"role":"user","content":[
					{"type":"tool_result","tool_use_id":"call_1","content":"sunny"},
					{"type":"tool_result","tool_use_id":"call_2","content":"rainy"},
					{"type":"text","text":"summarize"}
				]}
			],
			"tools":[{"name":"get_weather","description":"Get weather","input_schema":{"type":"object"}}],
			"tool_choice":{"type":"auto"}
		}`),
	}

	upstreamResp := &Response{
		ID:           "resp_123",
		Model:        "gpt-5",
		FinishReason: FinishStop,
		Message: Message{
			Role:    RoleAssistant,
			Content: []ContentBlock{{Type: ContentText, Text: RawTextFromString("Tokyo is sunny, Paris is rainy.")}},
		},
		Usage: &Usage{
			InputTokens:      600,
			CacheReadTokens:  400,
			CacheWriteTokens: 0,
			OutputTokens:     25,
			ReasoningTokens:  5,
		},
	}

	for _, srcProto := range allProtocols {
		req, err := DecodeRequest(srcProto, inboundFixtures[srcProto])
		if err != nil {
			t.Fatalf("DecodeRequest(%s): %v", srcProto, err)
		}
		for _, dstProto := range allProtocols {
			caps := DefaultCapabilities(dstProto)
			if err := ValidateRequestCapabilities(req, caps); err != nil {
				t.Fatalf("ValidateRequestCapabilities(%s->%s): %v", srcProto, dstProto, err)
			}
			encodedReq, err := EncodeRequest(dstProto, req, nil)
			if err != nil {
				t.Fatalf("EncodeRequest(%s->%s): %v", srcProto, dstProto, err)
			}
			redecodedReq, err := DecodeRequest(dstProto, encodedReq)
			if err != nil {
				t.Fatalf("re-DecodeRequest(%s->%s): %v body=%s", srcProto, dstProto, err, string(encodedReq))
			}
			if dstProto == ProtocolAnthropicMessages && (redecodedReq.MaxTokens == nil || *redecodedReq.MaxTokens <= 0) {
				t.Fatalf("anthropic target missing max_tokens default on %s->%s: %s", srcProto, dstProto, string(encodedReq))
			}

			upBytes, err := EncodeResponse(dstProto, upstreamResp, nil)
			if err != nil {
				t.Fatalf("EncodeResponse(%s): %v", dstProto, err)
			}
			decodedResp, err := DecodeResponse(dstProto, upBytes)
			if err != nil {
				t.Fatalf("DecodeResponse(%s): %v body=%s", dstProto, err, string(upBytes))
			}
			if decodedResp.Usage == nil || decodedResp.Usage.InputTokens != 600 || decodedResp.Usage.CacheReadTokens != 400 || decodedResp.Usage.OutputTokens != 25 {
				t.Fatalf("usage mismatch on %s: %+v", dstProto, decodedResp.Usage)
			}
			downBytes, err := EncodeResponse(srcProto, decodedResp, nil)
			if err != nil {
				t.Fatalf("EncodeResponse back to %s: %v", srcProto, err)
			}
			if !strings.Contains(string(downBytes), "Tokyo is sunny, Paris is rainy.") {
				t.Fatalf("lost assistant text in %s->%s: %s", srcProto, dstProto, string(downBytes))
			}
		}
	}
}

func TestMatrixThinkingReplayIsolation(t *testing.T) {
	anthropicThinkingReq, err := DecodeRequest(ProtocolAnthropicMessages, []byte(`{
		"model":"claude-sonnet-4-5",
		"max_tokens":512,
		"messages":[
			{"role":"user","content":"hi"},
			{"role":"assistant","content":[
				{"type":"thinking","thinking":"hmm","signature":"sig_abc"},
				{"type":"text","text":"hello"}
			]},
			{"role":"user","content":"next"}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EncodeRequest(ProtocolAnthropicMessages, anthropicThinkingReq, nil); err != nil {
		t.Fatalf("same-protocol anthropic thinking replay failed: %v", err)
	}
	if _, err := EncodeRequest(ProtocolOpenAIResponses, anthropicThinkingReq, nil); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest sending anthropic signature to openai_responses, got %v", err)
	}

	respThinkingReq, err := DecodeRequest(ProtocolOpenAIResponses, []byte(`{
		"model":"gpt-5",
		"input":[
			{"type":"message","role":"user","content":"hi"},
			{"type":"reasoning","id":"rs_1","status":"completed","summary":[],"encrypted_content":"enc_xyz"},
			{"type":"message","role":"user","content":"next"}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := EncodeRequest(ProtocolOpenAIResponses, respThinkingReq, nil)
	if err != nil || !strings.Contains(string(out), `"encrypted_content":"enc_xyz"`) {
		t.Fatalf("responses thinking replay failed: err=%v out=%s", err, out)
	}
	if _, err := EncodeRequest(ProtocolAnthropicMessages, respThinkingReq, nil); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest sending responses encrypted_content to anthropic, got %v", err)
	}
}

func TestMatrixCapabilityAndUnknownFieldRejections(t *testing.T) {
	for _, p := range allProtocols {
		if _, err := DecodeRequest(p, []byte(`{"model":"m","messages":[],"input":[],"unknown_param":1}`)); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("%s accepted unknown field: %v", p, err)
		}
	}

	reqFile := &Request{
		Model: "m",
		Messages: []Message{{
			Role:    RoleUser,
			Content: []ContentBlock{{Type: ContentFile, Media: MediaSource{Kind: MediaURL, URL: "https://example.com/a.pdf"}}},
		}},
	}
	if err := ValidateRequestCapabilities(reqFile, DefaultCapabilities(ProtocolOpenAIChat)); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("expected CapFile rejection on openai_chat, got %v", err)
	}

	reqDev := &Request{
		Model: "m",
		Messages: []Message{{
			Role:    RoleDeveloper,
			Content: []ContentBlock{{Type: ContentText, Text: RawTextFromString("rules")}},
		}},
	}
	if err := ValidateRequestCapabilities(reqDev, DefaultCapabilities(ProtocolAnthropicMessages)); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("expected CapDeveloperRole rejection on anthropic, got %v", err)
	}

	reqHosted := &Request{
		Model: "m",
		Tools: []Tool{{Type: ToolWebSearch}},
	}
	if err := ValidateRequestCapabilities(reqHosted, DefaultCapabilities(ProtocolOpenAIResponses)); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("expected hosted web_search disabled by default, got %v", err)
	}
	optInCaps, err := ResolveCapabilities(ProtocolOpenAIResponses, []byte(`{"hosted_web_search":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if optInCaps.Has(CapHostedWebSearch) {
		t.Fatalf("stateless capability resolution enabled hosted web_search: %032b", optInCaps)
	}
	if err := ValidateRequestCapabilities(reqHosted, optInCaps); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("expected hosted web_search to remain out of scope, got %v", err)
	}
}

func TestMatrixResponsesOrderedOutputIndexSyncAndStream(t *testing.T) {
	resp := &Response{
		ID:           "resp_ord",
		Model:        "gpt-5",
		FinishReason: FinishToolCalls,
		Message: Message{
			Role: RoleAssistant,
			Content: []ContentBlock{
				{Type: ContentText, Text: RawTextFromString("first")},
				{Type: ContentToolCall, ToolCallID: "call_1", ToolName: "lookup", Arguments: []byte(`{"q":"a"}`)},
				{Type: ContentText, Text: RawTextFromString("second")},
			},
		},
	}
	syncBytes, err := EncodeResponse(ProtocolOpenAIResponses, resp, nil)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Output []struct {
			Type string `json:"type"`
		} `json:"output"`
	}
	if err := json.Unmarshal(syncBytes, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Output) != 3 ||
		parsed.Output[0].Type != "message" ||
		parsed.Output[1].Type != "function_call" ||
		parsed.Output[2].Type != "message" {
		t.Fatalf("sync Responses output order broken: %+v", parsed.Output)
	}

	w, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "gpt-5"})
	if err != nil {
		t.Fatal(err)
	}
	events := []StreamEvent{
		{Kind: EventResponseStart, ResponseID: "resp_ord"},
		{Kind: EventContentBlockStart, BlockIndex: 0, BlockType: ContentText},
		{Kind: EventContentBlockDelta, BlockIndex: 0, BlockType: ContentText, TextDelta: "first"},
		{Kind: EventContentBlockStop, BlockIndex: 0},
		{Kind: EventContentBlockStart, BlockIndex: 1, BlockType: ContentToolCall, ToolCallID: "call_1", ToolName: "lookup"},
		{Kind: EventToolInputDelta, BlockIndex: 1, ToolArgsJSON: `{"q":"a"}`},
		{Kind: EventContentBlockStop, BlockIndex: 1},
		{Kind: EventContentBlockStart, BlockIndex: 2, BlockType: ContentText},
		{Kind: EventContentBlockDelta, BlockIndex: 2, BlockType: ContentText, TextDelta: "second"},
		{Kind: EventContentBlockStop, BlockIndex: 2},
		{Kind: EventResponseCompleted, FinishReason: FinishToolCalls},
	}
	var sseBuf []byte
	for _, ev := range events {
		sseBuf, err = w.WriteEvent(ev, sseBuf)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(string(sseBuf), `"output_index":0,"item":{"type":"message"`) ||
		!strings.Contains(string(sseBuf), `"output_index":1,"item":{"type":"function_call"`) ||
		!strings.Contains(string(sseBuf), `"output_index":2,"item":{"type":"message"`) {
		t.Fatalf("streaming Responses output_index order wrong: %s", string(sseBuf))
	}
}

func TestMatrixUsageFourBucketsRoundTrip(t *testing.T) {
	u := Usage{
		InputTokens:      600,
		OutputTokens:     150,
		CacheReadTokens:  400,
		CacheWriteTokens: 50,
		ReasoningTokens:  30,
	}
	resp := &Response{
		ID:           "r_u",
		Model:        "m",
		FinishReason: FinishStop,
		Message:      Message{Role: RoleAssistant, Content: []ContentBlock{{Type: ContentText, Text: RawTextFromString("ok")}}},
		Usage:        &u,
	}
	for _, p := range allProtocols {
		raw, err := EncodeResponse(p, resp, nil)
		if err != nil {
			t.Fatal(err)
		}
		back, err := DecodeResponse(p, raw)
		if err != nil {
			t.Fatal(err)
		}
		if back.Usage == nil || back.Usage.CacheReadTokens != 400 || back.Usage.CacheWriteTokens != 50 || back.Usage.OutputTokens != 150 {
			t.Fatalf("%s usage mismatch: %+v", p, back.Usage)
		}
		if p == ProtocolAnthropicMessages {
			if back.Usage.InputTokens != 600 || back.Usage.CacheWriteTokens != 50 {
				t.Fatalf("anthropic buckets lost: %+v", back.Usage)
			}
		} else {
			// OpenAI wire restores the separate cache_read and cache_write buckets.
			if back.Usage.InputTokens != 600 || back.Usage.ReasoningTokens != 30 {
				t.Fatalf("%s non-overlapping restoration wrong: %+v", p, back.Usage)
			}
		}
	}
}

func TestMatrixAll9StreamingCombinationsAndAssembler(t *testing.T) {
	streamFixtures := map[Protocol][]byte{
		ProtocolOpenAIChat: []byte("data: {\"id\":\"chat_1\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"Hello \"},\"finish_reason\":null}]}\n\n" +
			"data: {\"id\":\"chat_1\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"fn\",\"arguments\":\"\"}}]},\"finish_reason\":null}]}\n\n" +
			"data: {\"id\":\"chat_1\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"{\\\"x\\\":1}\"}}]},\"finish_reason\":null}]}\n\n" +
			"data: {\"id\":\"chat_1\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n" +
			"data: {\"id\":\"chat_1\",\"model\":\"m\",\"choices\":[],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":20,\"total_tokens\":120,\"prompt_tokens_details\":{\"cached_tokens\":30}}}\n\n" +
			"data: [DONE]\n\n"),

		ProtocolOpenAIResponses: []byte("event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\",\"model\":\"m\"}}\n\n" +
			"event: response.output_item.added\ndata: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"message\",\"id\":\"msg_0\",\"status\":\"in_progress\",\"role\":\"assistant\"}}\n\n" +
			"event: response.content_part.added\ndata: {\"type\":\"response.content_part.added\",\"item_id\":\"msg_0\",\"output_index\":0,\"content_index\":0,\"part\":{\"type\":\"output_text\",\"text\":\"\"}}\n\n" +
			"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"msg_0\",\"output_index\":0,\"content_index\":0,\"delta\":\"Hello \"}\n\n" +
			"event: response.content_part.done\ndata: {\"type\":\"response.content_part.done\",\"item_id\":\"msg_0\",\"output_index\":0,\"content_index\":0}\n\n" +
			"event: response.output_item.added\ndata: {\"type\":\"response.output_item.added\",\"output_index\":1,\"item\":{\"type\":\"function_call\",\"id\":\"fc_1\",\"call_id\":\"call_1\",\"name\":\"fn\",\"arguments\":\"\"}}\n\n" +
			"event: response.function_call_arguments.delta\ndata: {\"type\":\"response.function_call_arguments.delta\",\"item_id\":\"fc_1\",\"output_index\":1,\"delta\":\"{\\\"x\\\":1}\"}\n\n" +
			"event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"output_index\":1,\"item\":{\"type\":\"function_call\",\"id\":\"fc_1\",\"call_id\":\"call_1\",\"name\":\"fn\",\"arguments\":\"{\\\"x\\\":1}\"}}\n\n" +
			"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"usage\":{\"input_tokens\":100,\"output_tokens\":20,\"total_tokens\":120,\"input_tokens_details\":{\"cached_tokens\":30}}}}\n\n" +
			"data: [DONE]\n\n"),

		ProtocolAnthropicMessages: []byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"m\",\"usage\":{\"input_tokens\":70,\"cache_read_input_tokens\":30,\"cache_creation_input_tokens\":0,\"output_tokens\":1}}}\n\n" +
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello \"}}\n\n" +
			"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"tool_use\",\"id\":\"call_1\",\"name\":\"fn\",\"input\":{}}}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"x\\\":1}\"}}\n\n" +
			"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":1}\n\n" +
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":20}}\n\n" +
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"),
	}

	for _, upProto := range allProtocols {
		for _, downProto := range allProtocols {
			reader, err := NewStreamReader(upProto)
			if err != nil {
				t.Fatal(err)
			}
			writer, err := NewStreamWriter(downProto, StreamWriteContext{Model: "downstream-m", IncludeUsage: true})
			if err != nil {
				t.Fatal(err)
			}
			var validator StreamEventValidator
			assembler := NewStreamResponseAssembler()
			var outSSE []byte

			emit := func(ev StreamEvent) error {
				if err := validator.Accept(ev); err != nil {
					return err
				}
				assembler.Observe(ev)
				var wErr error
				outSSE, wErr = writer.WriteEvent(ev, outSSE)
				return wErr
			}

			raw := streamFixtures[upProto]
			// Feed in odd 7-byte chunks to verify streaming chunk boundary safety.
			for off := 0; off < len(raw); off += 7 {
				end := min(off+7, len(raw))
				if err := reader.Feed(raw[off:end], emit); err != nil {
					t.Fatalf("%s->%s Feed: %v", upProto, downProto, err)
				}
			}
			if err := reader.Finish(emit); err != nil {
				t.Fatalf("%s->%s Finish: %v", upProto, downProto, err)
			}
			if err := validator.CheckFinished(); err != nil {
				t.Fatalf("%s->%s CheckFinished: %v", upProto, downProto, err)
			}

			arch := assembler.Finalize(false)
			if arch.Text != "Hello " || len(arch.ToolCalls) != 1 || arch.ToolCalls[0].Name != "fn" || arch.ToolCalls[0].Arguments != `{"x":1}` {
				t.Fatalf("%s->%s bad assembled response: %+v", upProto, downProto, arch)
			}
			if arch.Usage == nil || arch.Usage.InputTokens != 70 || arch.Usage.CacheReadTokens != 30 || arch.Usage.OutputTokens != 20 {
				t.Fatalf("%s->%s bad usage: %+v", upProto, downProto, arch.Usage)
			}

			// Re-decode emitted downstream SSE to confirm structural validity on every target.
			downReader, err := NewStreamReader(downProto)
			if err != nil {
				t.Fatal(err)
			}
			var downValidator StreamEventValidator
			downAsm := NewStreamResponseAssembler()
			downEmit := func(ev StreamEvent) error {
				if err := downValidator.Accept(ev); err != nil {
					return err
				}
				downAsm.Observe(ev)
				return nil
			}
			if err := downReader.Feed(outSSE, downEmit); err != nil {
				t.Fatalf("%s->%s downstream feed failed: %v\nSSE:\n%s", upProto, downProto, err, string(outSSE))
			}
			if err := downReader.Finish(downEmit); err != nil {
				t.Fatalf("%s->%s downstream finish failed: %v", upProto, downProto, err)
			}
			if err := downValidator.CheckFinished(); err != nil {
				t.Fatalf("%s->%s downstream incomplete: %v\nSSE:\n%s", upProto, downProto, err, string(outSSE))
			}
			dArch := downAsm.Finalize(false)
			if dArch.Text != "Hello " || len(dArch.ToolCalls) != 1 || dArch.ToolCalls[0].Arguments != `{"x":1}` || dArch.Usage == nil || dArch.Usage.InputTokens != 70 {
				t.Fatalf("%s->%s downstream re-parse mismatch: %+v\nSSE:\n%s", upProto, downProto, dArch, string(outSSE))
			}
		}
	}
}

func TestMatrixErrorEnvelopes(t *testing.T) {
	openAIErr := []byte(`{"error":{"message":"rate limited","type":"rate_limit_error","param":null,"code":"too_many_requests"}}`)
	anthropicErr := []byte(`{"type":"error","error":{"type":"authentication_error","message":"bad api key"}}`)

	for _, src := range allProtocols {
		raw := openAIErr
		status := 429
		if src == ProtocolAnthropicMessages {
			raw = anthropicErr
			status = 401
		}
		env := DecodeError(src, status, raw)
		for _, dst := range allProtocols {
			outSt, outBody, err := EncodeError(dst, env, nil)
			if src != ProtocolAnthropicMessages && dst == ProtocolAnthropicMessages {
				if !errors.Is(err, ErrUnsupportedCapability) {
					t.Fatalf("%s->%s silently accepted OpenAI code: %v", src, dst, err)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			if outSt != status || !bytes.Contains(outBody, []byte(env.Message)) {
				t.Fatalf("%s->%s error conversion failed: (%d) %s", src, dst, outSt, string(outBody))
			}
		}
	}
}
