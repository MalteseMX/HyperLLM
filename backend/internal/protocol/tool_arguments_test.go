package protocol

import (
	"encoding/json"
	"errors"
	"testing"
	"unicode/utf8"
)

func TestOpenAIToolArgumentsPreserved(t *testing.T) {
	for _, arguments := range []string{"", " ", "{}", " { \"q\" : 1 } ", "{", "[]", "null", "42", "\"text\"", "invalid\nJSON"} {
		for _, source := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
			encodedArgs, err := json.Marshal(arguments)
			if err != nil {
				t.Fatal(err)
			}
			var body []byte
			if source == ProtocolOpenAIChat {
				body = []byte(`{"model":"m","messages":[{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":` + string(encodedArgs) + `}}]}]}`)
			} else {
				body = []byte(`{"model":"m","input":[{"type":"function_call","call_id":"call_1","name":"lookup","arguments":` + string(encodedArgs) + `}]}`)
			}
			req, err := DecodeRequest(source, body)
			if err != nil {
				t.Fatalf("%s arguments=%q: %v", source, arguments, err)
			}
			block := req.Messages[0].Content[0]
			if block.Arguments == nil || string(block.Arguments) != arguments {
				t.Fatalf("%s arguments=%q became %q", source, arguments, block.Arguments)
			}
			for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
				encoded, err := EncodeRequest(target, req, nil)
				if err != nil {
					t.Fatal(err)
				}
				roundTrip, err := DecodeRequest(target, encoded)
				if err != nil {
					t.Fatal(err)
				}
				if got := string(roundTrip.Messages[0].Content[0].Arguments); got != arguments {
					t.Fatalf("%s -> %s arguments=%q became %q", source, target, arguments, got)
				}
				response := &Response{ID: "r", Model: "m", Message: req.Messages[0], FinishReason: FinishToolCalls}
				wire, err := EncodeResponse(target, response, nil)
				if err != nil {
					t.Fatal(err)
				}
				decodedResponse, err := DecodeResponse(target, wire)
				if err != nil {
					t.Fatal(err)
				}
				if got := string(decodedResponse.Message.Content[0].Arguments); got != arguments {
					t.Fatalf("%s response arguments=%q became %q", target, arguments, got)
				}
			}
		}
	}
}

func FuzzOpenAIToolArguments(f *testing.F) {
	for _, seed := range []string{"", "{}", "{", " [1] ", "\"\\\n中文"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, arguments string) {
		if !utf8.ValidString(arguments) {
			return
		}
		message := Message{Role: RoleAssistant, Content: []ContentBlock{{Type: ContentToolCall, ToolCallID: "c", ToolName: "f", Arguments: []byte(arguments)}}}
		for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
			wire, err := EncodeRequest(target, &Request{Model: "m", Messages: []Message{message}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodeRequest(target, wire)
			if err != nil {
				t.Fatal(err)
			}
			if got := decoded.Messages[0].Content[0].Arguments; got == nil || string(got) != arguments {
				t.Fatalf("%s arguments=%q became %q", target, arguments, got)
			}
		}
	})
}

func TestAnthropicToolInputRequiresJSONObject(t *testing.T) {
	for _, arguments := range []string{"", " ", "{", "[]", "null", "42", "\"text\"", "{} trailing"} {
		message := Message{Role: RoleAssistant, Content: []ContentBlock{{Type: ContentToolCall, ToolCallID: "c", ToolName: "f", Arguments: []byte(arguments)}}}
		req := &Request{Model: "m", Messages: []Message{message}}
		if _, err := EncodeRequest(ProtocolAnthropicMessages, req, nil); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("request accepted arguments=%q, err=%v", arguments, err)
		}
		response := &Response{ID: "r", Model: "m", Message: message, FinishReason: FinishToolCalls}
		if _, err := EncodeResponse(ProtocolAnthropicMessages, response, nil); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("response accepted arguments=%q, err=%v", arguments, err)
		}
	}
}
