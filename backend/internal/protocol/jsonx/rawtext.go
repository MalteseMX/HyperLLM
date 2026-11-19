// Package jsonx implements zero-allocation UTF-8 JSON scanning, escaping, and RawText slicing.
package jsonx

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

const hexDigits = "0123456789abcdef"

// RawText holds a validated JSON string literal value either as a zero-copy
// escaped inner slice (when parsed from inbound UTF-8 JSON bytes) or as a Go string.
type RawText struct {
	raw []byte
	str string
}

// RawTextFromValidatedSlice wraps an already-validated JSON string interior (without quotes).
func RawTextFromValidatedSlice(escapedInner []byte) RawText {
	if escapedInner == nil {
		escapedInner = []byte{}
	}
	return RawText{raw: escapedInner}
}

// RawTextFromString wraps a materialized UTF-8 Go string.
func RawTextFromString(s string) RawText {
	return RawText{str: s}
}

// IsEmpty reports whether the RawText represents an empty string.
func (t RawText) IsEmpty() bool {
	if t.raw != nil {
		return len(t.raw) == 0
	}
	return len(t.str) == 0
}

// IsZero reports whether neither slice nor string is populated.
func (t RawText) IsZero() bool {
	return t.raw == nil && t.str == ""
}

// String materializes the decoded UTF-8 string value. If raw contains no
// backslash escapes, conversion avoids unescaping overhead.
func (t RawText) String() string {
	if t.raw == nil {
		return t.str
	}
	if len(t.raw) == 0 {
		return ""
	}
	if bytes.IndexByte(t.raw, '\\') < 0 {
		return string(t.raw)
	}
	decoded, err := unescapeJSONString(t.raw)
	if err != nil {
		return string(t.raw)
	}
	return decoded
}

// WriteJSONString appends a valid quoted JSON string to dst.
func (t RawText) WriteJSONString(dst []byte) []byte {
	if t.raw != nil {
		dst = append(dst, '"')
		dst = append(dst, t.raw...)
		dst = append(dst, '"')
		return dst
	}
	return AppendEscapedJSONString(dst, t.str)
}

// WriteConcatJSONString concatenates segs into a single quoted JSON string.
// When all segments carry validated raw JSON slices, concatenation appends raw
// escaped segments directly without decode/re-escape cycles.
func WriteConcatJSONString(dst []byte, segs ...RawText) []byte {
	allRaw := true
	for _, seg := range segs {
		if seg.raw == nil && seg.str != "" {
			allRaw = false
			break
		}
	}
	if allRaw {
		dst = append(dst, '"')
		for _, seg := range segs {
			dst = append(dst, seg.raw...)
		}
		dst = append(dst, '"')
		return dst
	}

	dst = append(dst, '"')
	for _, seg := range segs {
		if seg.raw != nil {
			dst = append(dst, seg.raw...)
		} else {
			dst = appendEscapedInner(dst, seg.str)
		}
	}
	dst = append(dst, '"')
	return dst
}

// AppendEscapedJSONString appends a quoted RFC 8259 JSON string for s to dst.
func AppendEscapedJSONString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	dst = appendEscapedInner(dst, s)
	dst = append(dst, '"')
	return dst
}

func appendEscapedInner(dst []byte, s string) []byte {
	start := 0
	for i := 0; i < len(s); {
		b := s[i]
		if b < 0x80 {
			if b >= 0x20 && b != '"' && b != '\\' {
				i++
				continue
			}
			dst = append(dst, s[start:i]...)
			switch b {
			case '"':
				dst = append(dst, '\\', '"')
			case '\\':
				dst = append(dst, '\\', '\\')
			case '\b':
				dst = append(dst, '\\', 'b')
			case '\f':
				dst = append(dst, '\\', 'f')
			case '\n':
				dst = append(dst, '\\', 'n')
			case '\r':
				dst = append(dst, '\\', 'r')
			case '\t':
				dst = append(dst, '\\', 't')
			default:
				dst = append(dst, '\\', 'u', '0', '0', hexDigits[b>>4], hexDigits[b&0x0f])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			dst = append(dst, s[start:i]...)
			dst = append(dst, `\ufffd`...)
			i++
			start = i
			continue
		}
		i += size
	}
	return append(dst, s[start:]...)
}

// ValidateJSONStringAndSlice scans a quoted JSON string starting at src[pos] == '"',
// verifying RFC 8259 escapes, UTF-16 surrogate pairs, and RFC 3629 UTF-8 bytes.
func ValidateJSONStringAndSlice(src []byte, pos int) (inner []byte, nextPos int, hasEscape bool, err error) {
	if pos >= len(src) || src[pos] != '"' {
		return nil, pos, false, &ParseError{Offset: pos, Message: "expected JSON string opening quote"}
	}
	pos++
	start := pos
	for pos < len(src) {
		b := src[pos]
		if b < 0x20 {
			return nil, pos, hasEscape, &ParseError{Offset: pos, Message: "unescaped control character in JSON string"}
		}
		if b < 0x80 {
			if b == '"' {
				return src[start:pos], pos + 1, hasEscape, nil
			}
			if b != '\\' {
				pos++
				continue
			}
			hasEscape = true
			pos++
			if pos >= len(src) {
				return nil, pos, true, &ParseError{Offset: pos, Message: "unterminated JSON string escape"}
			}
			esc := src[pos]
			switch esc {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				pos++
			case 'u':
				if pos+5 > len(src) {
					return nil, pos, true, &ParseError{Offset: pos, Message: "truncated \\u escape"}
				}
				u1, ok := parseHex4(src[pos+1 : pos+5])
				if !ok {
					return nil, pos, true, &ParseError{Offset: pos, Message: "invalid hex digit in \\u escape"}
				}
				pos += 5
				if u1 >= 0xD800 && u1 <= 0xDBFF {
					if pos+6 > len(src) || src[pos] != '\\' || src[pos+1] != 'u' {
						return nil, pos, true, &ParseError{Offset: pos, Message: "unpaired high UTF-16 surrogate"}
					}
					u2, ok2 := parseHex4(src[pos+2 : pos+6])
					if !ok2 || u2 < 0xDC00 || u2 > 0xDFFF {
						return nil, pos, true, &ParseError{Offset: pos, Message: "invalid low UTF-16 surrogate"}
					}
					pos += 6
				} else if u1 >= 0xDC00 && u1 <= 0xDFFF {
					return nil, pos, true, &ParseError{Offset: pos, Message: "unexpected low UTF-16 surrogate"}
				}
			default:
				return nil, pos, true, &ParseError{Offset: pos, Message: fmt.Sprintf("invalid JSON escape \\%c", esc)}
			}
			continue
		}
		_, size := utf8.DecodeRune(src[pos:])
		if size == 1 {
			return nil, pos, hasEscape, &ParseError{Offset: pos, Message: "invalid UTF-8 byte sequence in JSON string"}
		}
		pos += size
	}
	return nil, pos, hasEscape, &ParseError{Offset: start - 1, Message: "unterminated JSON string"}
}

func parseHex4(b []byte) (uint16, bool) {
	if len(b) != 4 {
		return 0, false
	}
	var dst [2]byte
	if _, err := hex.Decode(dst[:], b); err != nil {
		return 0, false
	}
	return uint16(dst[0])<<8 | uint16(dst[1]), true
}

func unescapeJSONString(inner []byte) (string, error) {
	out := make([]byte, 0, len(inner))
	for i := 0; i < len(inner); {
		b := inner[i]
		if b != '\\' {
			out = append(out, b)
			i++
			continue
		}
		i++
		if i >= len(inner) {
			return "", errors.New("truncated escape")
		}
		switch inner[i] {
		case '"', '\\', '/':
			out = append(out, inner[i])
			i++
		case 'b':
			out = append(out, '\b')
			i++
		case 'f':
			out = append(out, '\f')
			i++
		case 'n':
			out = append(out, '\n')
			i++
		case 'r':
			out = append(out, '\r')
			i++
		case 't':
			out = append(out, '\t')
			i++
		case 'u':
			if i+5 > len(inner) {
				return "", errors.New("truncated unicode escape")
			}
			u1, ok := parseHex4(inner[i+1 : i+5])
			if !ok {
				return "", errors.New("invalid unicode escape")
			}
			i += 5
			r := rune(u1)
			if utf16.IsSurrogate(r) {
				if u1 >= 0xD800 && u1 <= 0xDBFF && i+6 <= len(inner) && inner[i] == '\\' && inner[i+1] == 'u' {
					u2, ok2 := parseHex4(inner[i+2 : i+6])
					if ok2 {
						r = utf16.DecodeRune(rune(u1), rune(u2))
						i += 6
					}
				}
			}
			out = utf8.AppendRune(out, r)
		default:
			return "", fmt.Errorf("invalid escape %q", inner[i])
		}
	}
	return string(out), nil
}

// AppendEscapedStringValue parses or writes bool/number helpers alongside RawText.
func AppendJSONInt(dst []byte, v int) []byte {
	return strconv.AppendInt(dst, int64(v), 10)
}

func AppendJSONInt64(dst []byte, v int64) []byte {
	return strconv.AppendInt(dst, v, 10)
}

func AppendJSONFloat(dst []byte, v float64) []byte {
	return strconv.AppendFloat(dst, v, 'g', -1, 64)
}
