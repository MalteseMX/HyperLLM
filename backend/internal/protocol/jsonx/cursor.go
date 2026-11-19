package jsonx

import (
	"fmt"
	"strconv"
)

const MaxDepth = 256

// ParseError describes a JSON syntax, UTF-8, type, or unknown-field error at byte Offset.
type ParseError struct {
	Offset  int
	Message string
	Unknown bool
	Field   string
}

func (e *ParseError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s (field=%s, offset=%d)", e.Message, e.Field, e.Offset)
	}
	return fmt.Sprintf("%s (offset=%d)", e.Message, e.Offset)
}

// UnknownFieldError constructs a standardized unknown-field ParseError.
func UnknownFieldError(offset int, field []byte) *ParseError {
	return &ParseError{
		Offset:  offset,
		Message: "unknown field " + string(field),
		Unknown: true,
		Field:   string(field),
	}
}

// Cursor scans UTF-8 JSON bytes directly without building intermediate DOM maps.
type Cursor struct {
	src   []byte
	pos   int
	depth int
}

// NewCursor creates a JSON cursor starting at offset 0 of src.
func NewCursor(src []byte) Cursor {
	return Cursor{src: src}
}

// Pos returns the current byte offset.
func (c *Cursor) Pos() int {
	return c.pos
}

// SkipWS advances past RFC 8259 JSON whitespace.
func (c *Cursor) SkipWS() {
	for c.pos < len(c.src) {
		switch c.src[c.pos] {
		case ' ', '\t', '\r', '\n':
			c.pos++
		default:
			return
		}
	}
}

// EOF reports whether no non-whitespace bytes remain.
func (c *Cursor) EOF() bool {
	c.SkipWS()
	return c.pos >= len(c.src)
}

// ExpectEOF verifies that only trailing JSON whitespace remains.
func (c *Cursor) ExpectEOF() error {
	c.SkipWS()
	if c.pos < len(c.src) {
		return &ParseError{Offset: c.pos, Message: "unexpected trailing JSON data"}
	}
	return nil
}

// Peek returns the next non-whitespace byte without consuming it.
func (c *Cursor) Peek() (byte, bool) {
	c.SkipWS()
	if c.pos >= len(c.src) {
		return 0, false
	}
	return c.src[c.pos], true
}

// PeekNull returns true without consuming if next token starts with 'n'; otherwise false.
func (c *Cursor) TryConsumeNull() bool {
	c.SkipWS()
	if c.pos+4 <= len(c.src) &&
		c.src[c.pos] == 'n' &&
		c.src[c.pos+1] == 'u' &&
		c.src[c.pos+2] == 'l' &&
		c.src[c.pos+3] == 'l' {
		c.pos += 4
		return true
	}
	return false
}

// ReadRawText parses a JSON string literal into a zero-copy validated RawText.
func (c *Cursor) ReadRawText() (RawText, error) {
	c.SkipWS()
	inner, nextPos, _, err := ValidateJSONStringAndSlice(c.src, c.pos)
	if err != nil {
		return RawText{}, err
	}
	c.pos = nextPos
	return RawTextFromValidatedSlice(inner), nil
}

// ReadString parses a JSON string literal and returns a materialized UTF-8 string.
func (c *Cursor) ReadString() (string, error) {
	rt, err := c.ReadRawText()
	if err != nil {
		return "", err
	}
	return rt.String(), nil
}

// ReadBool parses true or false.
func (c *Cursor) ReadBool() (bool, error) {
	c.SkipWS()
	if c.pos+4 <= len(c.src) && string(c.src[c.pos:c.pos+4]) == "true" {
		c.pos += 4
		return true, nil
	}
	if c.pos+5 <= len(c.src) && string(c.src[c.pos:c.pos+5]) == "false" {
		c.pos += 5
		return false, nil
	}
	return false, &ParseError{Offset: c.pos, Message: "expected JSON boolean"}
}

// ReadInt64 parses an integer JSON number.
func (c *Cursor) ReadInt64() (int64, error) {
	tok, err := c.readNumberToken()
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseInt(string(tok), 10, 64)
	if err != nil {
		return 0, &ParseError{Offset: c.pos, Message: "expected integer JSON number"}
	}
	return v, nil
}

// ReadInt parses an integer JSON number fitting in int.
func (c *Cursor) ReadInt() (int, error) {
	v, err := c.ReadInt64()
	if err != nil {
		return 0, err
	}
	return int(v), nil
}

// ReadFloat64 parses a floating-point or integer JSON number.
func (c *Cursor) ReadFloat64() (float64, error) {
	tok, err := c.readNumberToken()
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseFloat(string(tok), 64)
	if err != nil {
		return 0, &ParseError{Offset: c.pos, Message: "expected JSON number"}
	}
	return v, nil
}

// ReadRawValue validates one full JSON value and returns its exact byte slice.
func (c *Cursor) ReadRawValue() ([]byte, error) {
	c.SkipWS()
	start := c.pos
	if err := c.SkipValue(); err != nil {
		return nil, err
	}
	return c.src[start:c.pos], nil
}

// SkipValue validates and skips one complete JSON value.
func (c *Cursor) SkipValue() error {
	c.SkipWS()
	if c.pos >= len(c.src) {
		return &ParseError{Offset: c.pos, Message: "unexpected end of JSON input"}
	}
	switch c.src[c.pos] {
	case '{':
		return c.ReadObject(func(_ []byte) error {
			return c.SkipValue()
		})
	case '[':
		return c.ReadArray(func(_ int) error {
			return c.SkipValue()
		})
	case '"':
		_, nextPos, _, err := ValidateJSONStringAndSlice(c.src, c.pos)
		if err != nil {
			return err
		}
		c.pos = nextPos
		return nil
	case 't':
		if c.pos+4 <= len(c.src) && string(c.src[c.pos:c.pos+4]) == "true" {
			c.pos += 4
			return nil
		}
		return &ParseError{Offset: c.pos, Message: "invalid literal"}
	case 'f':
		if c.pos+5 <= len(c.src) && string(c.src[c.pos:c.pos+5]) == "false" {
			c.pos += 5
			return nil
		}
		return &ParseError{Offset: c.pos, Message: "invalid literal"}
	case 'n':
		if c.pos+4 <= len(c.src) && string(c.src[c.pos:c.pos+4]) == "null" {
			c.pos += 4
			return nil
		}
		return &ParseError{Offset: c.pos, Message: "invalid literal"}
	default:
		_, err := c.readNumberToken()
		return err
	}
}

// ReadObject iterates fields of a JSON object without allocating map entries.
// Keys without backslash escapes are passed directly as zero-copy sub-slices.
func (c *Cursor) ReadObject(fn func(key []byte) error) error {
	c.SkipWS()
	if c.pos >= len(c.src) || c.src[c.pos] != '{' {
		return &ParseError{Offset: c.pos, Message: "expected '{'"}
	}
	c.depth++
	if c.depth > MaxDepth {
		c.depth--
		return &ParseError{Offset: c.pos, Message: "JSON nesting depth exceeded"}
	}

	c.pos++
	c.SkipWS()
	if c.pos < len(c.src) && c.src[c.pos] == '}' {
		c.pos++
		c.depth--
		return nil
	}

	for {
		c.SkipWS()
		inner, nextPos, hasEsc, err := ValidateJSONStringAndSlice(c.src, c.pos)
		if err != nil {
			c.depth--
			return err
		}
		c.pos = nextPos
		key := inner
		if hasEsc {
			var keyBuf [64]byte
			decoded, decErr := unescapeJSONString(inner)
			if decErr != nil {
				c.depth--
				return &ParseError{Offset: c.pos, Message: decErr.Error()}
			}
			if len(decoded) <= len(keyBuf) {
				copy(keyBuf[:], decoded)
				key = keyBuf[:len(decoded)]
			} else {
				key = []byte(decoded)
			}
		}

		c.SkipWS()
		if c.pos >= len(c.src) || c.src[c.pos] != ':' {
			c.depth--
			return &ParseError{Offset: c.pos, Message: "expected ':' after object key"}
		}
		c.pos++

		beforeVal := c.pos
		if err := fn(key); err != nil {
			c.depth--
			return err
		}
		if c.pos == beforeVal {
			c.depth--
			return &ParseError{Offset: c.pos, Message: "object field consumer did not advance cursor"}
		}

		c.SkipWS()
		if c.pos >= len(c.src) {
			c.depth--
			return &ParseError{Offset: c.pos, Message: "unterminated JSON object"}
		}
		switch c.src[c.pos] {
		case ',':
			c.pos++
		case '}':
			c.pos++
			c.depth--
			return nil
		default:
			c.depth--
			return &ParseError{Offset: c.pos, Message: "expected ',' or '}' in JSON object"}
		}
	}
}

// ReadArray iterates elements of a JSON array cleanly.
func (c *Cursor) ReadArray(fn func(index int) error) error {
	c.SkipWS()
	if c.pos >= len(c.src) || c.src[c.pos] != '[' {
		return &ParseError{Offset: c.pos, Message: "expected '['"}
	}
	c.depth++
	if c.depth > MaxDepth {
		c.depth--
		return &ParseError{Offset: c.pos, Message: "JSON nesting depth exceeded"}
	}

	c.pos++
	c.SkipWS()
	if c.pos < len(c.src) && c.src[c.pos] == ']' {
		c.pos++
		c.depth--
		return nil
	}

	for idx := 0; ; idx++ {
		beforeVal := c.pos
		if err := fn(idx); err != nil {
			c.depth--
			return err
		}
		if c.pos == beforeVal {
			c.depth--
			return &ParseError{Offset: c.pos, Message: "array item consumer did not advance cursor"}
		}

		c.SkipWS()
		if c.pos >= len(c.src) {
			c.depth--
			return &ParseError{Offset: c.pos, Message: "unterminated JSON array"}
		}
		switch c.src[c.pos] {
		case ',':
			c.pos++
		case ']':
			c.pos++
			c.depth--
			return nil
		default:
			c.depth--
			return &ParseError{Offset: c.pos, Message: "expected ',' or ']' in JSON array"}
		}
	}
}

func (c *Cursor) readNumberToken() ([]byte, error) {
	c.SkipWS()
	start := c.pos
	if c.pos >= len(c.src) {
		return nil, &ParseError{Offset: c.pos, Message: "expected JSON number"}
	}
	if c.src[c.pos] == '-' {
		c.pos++
	}
	if c.pos >= len(c.src) {
		return nil, &ParseError{Offset: start, Message: "invalid JSON number"}
	}
	if c.src[c.pos] == '0' {
		c.pos++
		if c.pos < len(c.src) && c.src[c.pos] >= '0' && c.src[c.pos] <= '9' {
			return nil, &ParseError{Offset: start, Message: "leading zeros not allowed in JSON number"}
		}
	} else if c.src[c.pos] >= '1' && c.src[c.pos] <= '9' {
		c.pos++
		for c.pos < len(c.src) && c.src[c.pos] >= '0' && c.src[c.pos] <= '9' {
			c.pos++
		}
	} else {
		return nil, &ParseError{Offset: start, Message: "expected JSON number"}
	}

	if c.pos < len(c.src) && c.src[c.pos] == '.' {
		c.pos++
		if c.pos >= len(c.src) || c.src[c.pos] < '0' || c.src[c.pos] > '9' {
			return nil, &ParseError{Offset: c.pos, Message: "invalid fraction in JSON number"}
		}
		for c.pos < len(c.src) && c.src[c.pos] >= '0' && c.src[c.pos] <= '9' {
			c.pos++
		}
	}

	if c.pos < len(c.src) && (c.src[c.pos] == 'e' || c.src[c.pos] == 'E') {
		c.pos++
		if c.pos < len(c.src) && (c.src[c.pos] == '+' || c.src[c.pos] == '-') {
			c.pos++
		}
		if c.pos >= len(c.src) || c.src[c.pos] < '0' || c.src[c.pos] > '9' {
			return nil, &ParseError{Offset: c.pos, Message: "invalid exponent in JSON number"}
		}
		for c.pos < len(c.src) && c.src[c.pos] >= '0' && c.src[c.pos] <= '9' {
			c.pos++
		}
	}

	return c.src[start:c.pos], nil
}
