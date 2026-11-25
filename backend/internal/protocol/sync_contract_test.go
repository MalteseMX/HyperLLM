package protocol

import "testing"

func TestSynchronousTerminalReasonMatrix(t *testing.T) {
	cases := []struct {
		name   string
		finish FinishReason
		blocks []ContentBlock
	}{
		{
			name:   "stop",
			finish: FinishStop,
			blocks: []ContentBlock{{Type: ContentText, Text: RawTextFromString("done")}},
		},
		{
			name:   "length",
			finish: FinishLength,
			blocks: []ContentBlock{{Type: ContentText, Text: RawTextFromString("partial")}},
		},
		{
			name:   "content_filter",
			finish: FinishContentFilter,
			blocks: []ContentBlock{{Type: ContentText, Text: RawTextFromString("filtered")}},
		},
		{
			name:   "tool_calls",
			finish: FinishToolCalls,
			blocks: []ContentBlock{{Type: ContentToolCall, ToolCallID: "call_1", ToolName: "lookup", Arguments: []byte(`{"q":"x"}`)}},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			response := &Response{
				ID:           "resp_1",
				Model:        "m",
				Message:      Message{Role: RoleAssistant, Content: test.blocks},
				FinishReason: test.finish,
				Usage: &Usage{
					InputTokens:  3,
					OutputTokens: 2,
				},
			}
			for _, target := range allProtocols {
				wire, err := EncodeResponse(target, response, nil)
				if err != nil {
					t.Fatalf("EncodeResponse(%s): %v", target, err)
				}
				decoded, err := DecodeResponse(target, wire)
				if err != nil {
					t.Fatalf("DecodeResponse(%s): %v body=%s", target, err, wire)
				}
				if decoded.FinishReason != test.finish {
					t.Fatalf("%s changed finish reason: got=%q want=%q body=%s", target, decoded.FinishReason, test.finish, wire)
				}
				if decoded.Usage == nil || decoded.Usage.InputTokens != 3 || decoded.Usage.OutputTokens != 2 {
					t.Fatalf("%s changed usage: %+v body=%s", target, decoded.Usage, wire)
				}
			}
		})
	}
}

func FuzzSynchronousTerminalReasonMatrix(f *testing.F) {
	f.Add(uint8(0))
	f.Add(uint8(1))
	f.Add(uint8(2))
	f.Add(uint8(3))
	f.Fuzz(func(t *testing.T, selector uint8) {
		finishes := []FinishReason{FinishStop, FinishLength, FinishContentFilter, FinishToolCalls}
		finish := finishes[int(selector)%len(finishes)]
		blocks := []ContentBlock{{Type: ContentText, Text: RawTextFromString("value")}}
		if finish == FinishToolCalls {
			blocks = []ContentBlock{{Type: ContentToolCall, ToolCallID: "call_1", ToolName: "lookup", Arguments: []byte(`{}`)}}
		}
		response := &Response{
			ID:           "resp_fuzz",
			Model:        "m",
			Message:      Message{Role: RoleAssistant, Content: blocks},
			FinishReason: finish,
			Usage:        &Usage{InputTokens: 1, OutputTokens: 1},
		}
		for _, target := range allProtocols {
			wire, err := EncodeResponse(target, response, nil)
			if err != nil {
				t.Fatalf("EncodeResponse(%s): %v", target, err)
			}
			decoded, err := DecodeResponse(target, wire)
			if err != nil || decoded.FinishReason != finish {
				t.Fatalf("%s changed finish reason: got=%+v err=%v body=%s", target, decoded, err, wire)
			}
		}
	})
}
