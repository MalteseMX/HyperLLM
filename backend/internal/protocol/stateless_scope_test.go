package protocol

import (
	"bytes"
	"errors"
	"testing"
)

func TestRequestConversionStaysStateless(t *testing.T) {
	base := &Request{Model: "m", Messages: []Message{{Role: RoleUser, Content: []ContentBlock{{Type: ContentText, Text: RawTextFromString("hi")}}}}}
	for _, target := range allProtocols {
		wire, err := EncodeRequest(target, base, nil)
		if err != nil {
			t.Fatalf("stateless %s request failed: %v", target, err)
		}
		if target == ProtocolOpenAIResponses && !bytes.Contains(wire, []byte(`"store":false`)) {
			t.Fatalf("Responses request did not explicitly disable storage: %s", wire)
		}
	}

	storeFalse, backgroundFalse := false, false
	base.State.Store = &storeFalse
	base.State.Background = &backgroundFalse
	for _, target := range allProtocols {
		wire, err := EncodeRequest(target, base, nil)
		if err != nil {
			t.Fatalf("false state flags on %s: %v", target, err)
		}
		if target == ProtocolOpenAIResponses && !bytes.Contains(wire, []byte(`"background":false`)) {
			t.Fatalf("explicit background=false was not preserved: %s", wire)
		}
	}

	storeTrue, backgroundTrue := true, true
	for _, request := range []*Request{
		{Model: "m", State: State{Store: &storeTrue}},
		{Model: "m", State: State{Background: &backgroundTrue}},
		{Model: "m", State: State{PreviousResponseID: "resp_1"}},
	} {
		for _, target := range allProtocols {
			if _, err := EncodeRequest(target, request, nil); !errors.Is(err, ErrUnsupportedCapability) {
				t.Fatalf("%s accepted stateful request %+v, err=%v", target, request.State, err)
			}
		}
	}
}

func TestDecodeRejectsStatefulResponsesOptions(t *testing.T) {
	for _, field := range []string{`"store":true`, `"background":true`, `"previous_response_id":"resp_1"`} {
		body := []byte(`{"model":"m","input":[],` + field + `}`)
		if _, err := DecodeRequest(ProtocolOpenAIResponses, body); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("accepted %s, err=%v", field, err)
		}
	}
}

func TestDefaultProtocolCapabilitiesExcludeStatefulResponses(t *testing.T) {
	for _, target := range allProtocols {
		caps := DefaultCapabilities(target)
		if caps.Has(CapStatePrevResponseID) || caps.Has(CapStateStore) || caps.Has(CapStateBackground) {
			t.Fatalf("%s default capabilities include stateful options: %032b", target, caps)
		}
	}
	storeFalse, backgroundFalse := false, false
	if err := ValidateRequestCapabilities(&Request{State: State{Store: &storeFalse, Background: &backgroundFalse}}, DefaultCapabilities(ProtocolOpenAIResponses)); err != nil {
		t.Fatalf("false state flags rejected: %v", err)
	}
}

func FuzzStatelessRequestFlags(f *testing.F) {
	f.Add(false, false, "")
	f.Add(true, false, "")
	f.Add(false, true, "")
	f.Add(false, false, "resp_1")
	f.Fuzz(func(t *testing.T, store, background bool, previousResponseID string) {
		request := &Request{Model: "m", State: State{PreviousResponseID: previousResponseID}}
		if store {
			request.State.Store = &store
		}
		if background {
			request.State.Background = &background
		}
		stateful := store || background || previousResponseID != ""
		for _, target := range allProtocols {
			_, err := EncodeRequest(target, request, nil)
			if stateful && !errors.Is(err, ErrUnsupportedCapability) {
				t.Fatalf("%s accepted stateful options, err=%v", target, err)
			}
			if !stateful && err != nil {
				t.Fatalf("%s rejected stateless flags, err=%v", target, err)
			}
		}
	})
}
