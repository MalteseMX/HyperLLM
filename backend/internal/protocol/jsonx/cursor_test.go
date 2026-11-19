package jsonx

import (
	"testing"
)

func TestRawTextZeroCopyEscapingAndConcat(t *testing.T) {
	src := []byte(`"hello \"world\"\n\u4e2d\u6587\ud83d\ude00"`)
	inner, nextPos, hasEsc, err := ValidateJSONStringAndSlice(src, 0)
	if err != nil || nextPos != len(src) || !hasEsc {
		t.Fatalf("ValidateJSONStringAndSlice = (%q, %d, %v, %v)", inner, nextPos, hasEsc, err)
	}
	rt := RawTextFromValidatedSlice(inner)
	out := rt.WriteJSONString(nil)
	if string(out) != string(src) {
		t.Fatalf("WriteJSONString = %q, want %q", out, src)
	}
	if got := rt.String(); got != "hello \"world\"\n中文😀" {
		t.Fatalf("String() = %q", got)
	}

	concat := WriteConcatJSONString(nil, RawTextFromValidatedSlice([]byte(`abc\n`)), RawTextFromValidatedSlice([]byte(`def`)))
	if string(concat) != `"abc\ndef"` {
		t.Fatalf("WriteConcatJSONString = %q", concat)
	}

	mixed := WriteConcatJSONString(nil, RawTextFromValidatedSlice([]byte(`abc`)), RawTextFromString("\nxyz"))
	if string(mixed) != `"abc\nxyz"` {
		t.Fatalf("mixed WriteConcatJSONString = %q", mixed)
	}
}

func TestCursorRejectsBadJSONSurrogatesUTF8AndUnknownFields(t *testing.T) {
	badInputs := [][]byte{
		[]byte(`"\ud800"`),              // lone high surrogate
		[]byte(`"\udc00"`),              // lone low surrogate
		[]byte(`"\ud800\u0041"`),        // invalid low pair
		{'"', 0xff, '"'},                // invalid UTF-8
		[]byte(`"raw\n` + "\x01" + `"`), // unescaped control char
		[]byte(`01`),                    // leading zero
		[]byte(`{"a":1,}`),              // trailing comma
	}
	for _, in := range badInputs {
		cur := NewCursor(in)
		if err := cur.SkipValue(); err == nil {
			t.Fatalf("expected error for invalid JSON %q", in)
		}
	}

	src := []byte(`{"model":"gpt-5","max_tokens":128,"extra":true}`)
	cur := NewCursor(src)
	var model RawText
	var maxTok int
	var mask uint32
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "model":
			mask |= 1 << 0
			var e error
			model, e = cur.ReadRawText()
			return e
		case "max_tokens":
			mask |= 1 << 1
			var e error
			maxTok, e = cur.ReadInt()
			return e
		default:
			return UnknownFieldError(cur.Pos(), key)
		}
	})
	if err == nil {
		t.Fatal("expected unknown field error")
	}
	if model.String() != "gpt-5" || maxTok != 128 || mask != 3 {
		t.Fatalf("unexpected partial state: %v %v %v", model, maxTok, mask)
	}
}

func TestCursorReadRawTextZeroAllocs(t *testing.T) {
	src := []byte(`{"model":"gpt-5","content":"very long prompt without escapes"}`)
	allocs := testing.AllocsPerRun(50, func() {
		cur := NewCursor(src)
		err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "model", "content":
				_, e := cur.ReadRawText()
				return e
			default:
				return cur.SkipValue()
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs during cursor scan, got %v", allocs)
	}
}
