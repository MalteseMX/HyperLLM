package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	errInvalidJSON   = errors.New("invalid json")
	keyModel         = []byte("model")
	keyStream        = []byte("stream")
	keyStreamOptions = []byte("stream_options")
	keyIncludeUsage  = []byte("include_usage")
	doneSSEFrame     = []byte("data: [DONE]\n\n")
	// Pre-encoded HTTP/1.1 chunked terminator combining final SSE frame ("data: [DONE]\n\n", 14 = 0xe bytes)
	// and the zero-length HTTP chunked terminator ("0\r\n\r\n").
	doneChunkedFrame = []byte("e\r\ndata: [DONE]\n\n\r\n0\r\n\r\n")
)

type streamRequest struct {
	model        string
	stream       bool
	includeUsage bool
}

// parseStreamRequest validates RFC 8259 JSON syntax for the request object and extracts
// only model, stream, and stream_options.include_usage while rapidly skipping large
// irrelevant fields (such as messages) with SIMD-accelerated bytes.IndexByte scans.
func parseStreamRequest(data []byte) (streamRequest, error) {
	var req streamRequest
	n := len(data)
	i := skipWS(data, 0)
	if i >= n || data[i] != '{' {
		return req, errInvalidJSON
	}
	i = skipWS(data, i+1)
	if i >= n {
		return req, errInvalidJSON
	}
	if data[i] == '}' {
		i = skipWS(data, i+1)
		if i != n {
			return req, errInvalidJSON
		}
		return req, nil
	}
	for {
		if i >= n || data[i] != '"' {
			return req, errInvalidJSON
		}
		keyStart := i + 1
		keyEnd, hasEsc, next, err := scanString(data, i)
		if err != nil {
			return req, err
		}
		i = skipWS(data, next)
		if i >= n || data[i] != ':' {
			return req, errInvalidJSON
		}
		i = skipWS(data, i+1)
		if i >= n {
			return req, errInvalidJSON
		}

		rawKey := data[keyStart:keyEnd]
		var keyStr string
		if hasEsc {
			if err := json.Unmarshal(data[keyStart-1:next], &keyStr); err != nil {
				return req, errInvalidJSON
			}
		}

		switch {
		case (!hasEsc && bytes.Equal(rawKey, keyModel)) || (hasEsc && keyStr == "model"):
			if data[i] == 'n' {
				next, err = skipNull(data, i)
				if err != nil {
					return req, err
				}
				req.model = ""
				i = next
			} else if data[i] == '"' {
				valStart := i + 1
				valEnd, valEsc, nextIdx, err := scanString(data, i)
				if err != nil {
					return req, err
				}
				if !valEsc {
					req.model = string(data[valStart:valEnd])
				} else {
					var s string
					if err := json.Unmarshal(data[i:nextIdx], &s); err != nil {
						return req, errInvalidJSON
					}
					req.model = s
				}
				i = nextIdx
			} else {
				return req, errInvalidJSON
			}

		case (!hasEsc && bytes.Equal(rawKey, keyStream)) || (hasEsc && keyStr == "stream"):
			b, nextIdx, err := parseBoolOrNull(data, i)
			if err != nil {
				return req, err
			}
			req.stream = b
			i = nextIdx

		case (!hasEsc && bytes.Equal(rawKey, keyStreamOptions)) || (hasEsc && keyStr == "stream_options"):
			inc, nextIdx, err := parseStreamOptions(data, i)
			if err != nil {
				return req, err
			}
			req.includeUsage = inc
			i = nextIdx

		default:
			nextIdx, err := skipValue(data, i, 0)
			if err != nil {
				return req, err
			}
			i = nextIdx
		}

		i = skipWS(data, i)
		if i >= n {
			return req, errInvalidJSON
		}
		if data[i] == ',' {
			i = skipWS(data, i+1)
			continue
		}
		if data[i] == '}' {
			i = skipWS(data, i+1)
			if i != n {
				return req, errInvalidJSON
			}
			return req, nil
		}
		return req, errInvalidJSON
	}
}

func parseStreamOptions(data []byte, i int) (bool, int, error) {
	n := len(data)
	if i >= n {
		return false, 0, errInvalidJSON
	}
	if data[i] == 'n' {
		next, err := skipNull(data, i)
		return false, next, err
	}
	if data[i] != '{' {
		return false, 0, errInvalidJSON
	}
	i = skipWS(data, i+1)
	if i >= n {
		return false, 0, errInvalidJSON
	}
	if data[i] == '}' {
		return false, i + 1, nil
	}
	includeUsage := false
	for {
		if i >= n || data[i] != '"' {
			return false, 0, errInvalidJSON
		}
		keyStart := i + 1
		keyEnd, hasEsc, next, err := scanString(data, i)
		if err != nil {
			return false, 0, err
		}
		i = skipWS(data, next)
		if i >= n || data[i] != ':' {
			return false, 0, errInvalidJSON
		}
		i = skipWS(data, i+1)
		if i >= n {
			return false, 0, errInvalidJSON
		}
		rawKey := data[keyStart:keyEnd]
		var keyStr string
		if hasEsc {
			if err := json.Unmarshal(data[keyStart-1:next], &keyStr); err != nil {
				return false, 0, errInvalidJSON
			}
		}
		if (!hasEsc && bytes.Equal(rawKey, keyIncludeUsage)) || (hasEsc && keyStr == "include_usage") {
			b, nextIdx, err := parseBoolOrNull(data, i)
			if err != nil {
				return false, 0, err
			}
			includeUsage = b
			i = nextIdx
		} else {
			nextIdx, err := skipValue(data, i, 1)
			if err != nil {
				return false, 0, err
			}
			i = nextIdx
		}
		i = skipWS(data, i)
		if i >= n {
			return false, 0, errInvalidJSON
		}
		if data[i] == ',' {
			i = skipWS(data, i+1)
			continue
		}
		if data[i] == '}' {
			return includeUsage, i + 1, nil
		}
		return false, 0, errInvalidJSON
	}
}

func skipWS(data []byte, i int) int {
	for i < len(data) {
		switch data[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

func skipNull(data []byte, i int) (int, error) {
	if i+4 <= len(data) && string(data[i:i+4]) == "null" {
		return i + 4, nil
	}
	return 0, errInvalidJSON
}

func parseBoolOrNull(data []byte, i int) (bool, int, error) {
	if i+4 <= len(data) && string(data[i:i+4]) == "true" {
		return true, i + 4, nil
	}
	if i+5 <= len(data) && string(data[i:i+5]) == "false" {
		return false, i + 5, nil
	}
	if i+4 <= len(data) && string(data[i:i+4]) == "null" {
		return false, i + 4, nil
	}
	return false, 0, errInvalidJSON
}

// scanString scans a JSON string starting at data[i] == '"'.
// Uses bytes.IndexByte (SIMD-accelerated) to fly past long unescaped runs.
func scanString(data []byte, i int) (contentEnd int, hasEsc bool, next int, err error) {
	n := len(data)
	i++ // skip opening '"'
	for i < n {
		// Fast path: find next '"' using SIMD IndexByte, then check if a '\' or control char appears before it.
		q := bytes.IndexByte(data[i:], '"')
		if q < 0 {
			return 0, false, 0, errInvalidJSON
		}
		seg := data[i : i+q]
		bs := bytes.IndexByte(seg, '\\')
		if bs < 0 {
			// Verify no unescaped control chars (< 0x20) in seg.
			if hasControlChar(seg) {
				return 0, false, 0, errInvalidJSON
			}
			end := i + q
			return end, hasEsc, end + 1, nil
		}
		if hasControlChar(seg[:bs]) {
			return 0, false, 0, errInvalidJSON
		}
		hasEsc = true
		i += bs + 1 // point to escaped char
		if i >= n {
			return 0, false, 0, errInvalidJSON
		}
		switch data[i] {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			i++
		case 'u':
			if i+5 > n {
				return 0, false, 0, errInvalidJSON
			}
			for j := 1; j <= 4; j++ {
				if !isHex(data[i+j]) {
					return 0, false, 0, errInvalidJSON
				}
			}
			i += 5
		default:
			return 0, false, 0, errInvalidJSON
		}
	}
	return 0, false, 0, errInvalidJSON
}

func hasControlChar(b []byte) bool {
	// Fast word-at-a-time SWAR scan for any byte < 0x20.
	i := 0
	for ; i+8 <= len(b); i += 8 {
		v := uint64(b[i]) | uint64(b[i+1])<<8 | uint64(b[i+2])<<16 | uint64(b[i+3])<<24 |
			uint64(b[i+4])<<32 | uint64(b[i+5])<<40 | uint64(b[i+6])<<48 | uint64(b[i+7])<<56
		// Any byte < 0x20 has ((v - 0x2020...) & ~v & 0x8080...) != 0.
		if ((v - 0x2020202020202020) & ^v & 0x8080808080808080) != 0 {
			return true
		}
	}
	for ; i < len(b); i++ {
		if b[i] < 0x20 {
			return true
		}
	}
	return false
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

const maxJSONDepth = 1000

func skipValue(data []byte, i int, depth int) (int, error) {
	if depth > maxJSONDepth {
		return 0, errInvalidJSON
	}
	n := len(data)
	if i >= n {
		return 0, errInvalidJSON
	}
	switch data[i] {
	case '"':
		_, _, next, err := scanString(data, i)
		return next, err
	case '{':
		i = skipWS(data, i+1)
		if i >= n {
			return 0, errInvalidJSON
		}
		if data[i] == '}' {
			return i + 1, nil
		}
		for {
			if i >= n || data[i] != '"' {
				return 0, errInvalidJSON
			}
			_, _, next, err := scanString(data, i)
			if err != nil {
				return 0, err
			}
			i = skipWS(data, next)
			if i >= n || data[i] != ':' {
				return 0, errInvalidJSON
			}
			i = skipWS(data, i+1)
			next, err = skipValue(data, i, depth+1)
			if err != nil {
				return 0, err
			}
			i = skipWS(data, next)
			if i >= n {
				return 0, errInvalidJSON
			}
			if data[i] == ',' {
				i = skipWS(data, i+1)
				continue
			}
			if data[i] == '}' {
				return i + 1, nil
			}
			return 0, errInvalidJSON
		}
	case '[':
		i = skipWS(data, i+1)
		if i >= n {
			return 0, errInvalidJSON
		}
		if data[i] == ']' {
			return i + 1, nil
		}
		for {
			next, err := skipValue(data, i, depth+1)
			if err != nil {
				return 0, err
			}
			i = skipWS(data, next)
			if i >= n {
				return 0, errInvalidJSON
			}
			if data[i] == ',' {
				i = skipWS(data, i+1)
				continue
			}
			if data[i] == ']' {
				return i + 1, nil
			}
			return 0, errInvalidJSON
		}
	case 't':
		if i+4 <= n && string(data[i:i+4]) == "true" {
			return i + 4, nil
		}
		return 0, errInvalidJSON
	case 'f':
		if i+5 <= n && string(data[i:i+5]) == "false" {
			return i + 5, nil
		}
		return 0, errInvalidJSON
	case 'n':
		return skipNull(data, i)
	default:
		return skipNumber(data, i)
	}
}

func skipNumber(data []byte, i int) (int, error) {
	n := len(data)
	if i < n && data[i] == '-' {
		i++
	}
	if i >= n {
		return 0, errInvalidJSON
	}
	if data[i] == '0' {
		i++
	} else if data[i] >= '1' && data[i] <= '9' {
		i++
		for i < n && data[i] >= '0' && data[i] <= '9' {
			i++
		}
	} else {
		return 0, errInvalidJSON
	}
	if i < n && data[i] == '.' {
		i++
		if i >= n || data[i] < '0' || data[i] > '9' {
			return 0, errInvalidJSON
		}
		for i < n && data[i] >= '0' && data[i] <= '9' {
			i++
		}
	}
	if i < n && (data[i] == 'e' || data[i] == 'E') {
		i++
		if i < n && (data[i] == '+' || data[i] == '-') {
			i++
		}
		if i >= n || data[i] < '0' || data[i] > '9' {
			return 0, errInvalidJSON
		}
		for i < n && data[i] >= '0' && data[i] <= '9' {
			i++
		}
	}
	return i, nil
}

// frameTemplates holds pre-built immutable JSON fragments derived from server config.
type frameTemplates struct {
	frameTokens   int
	remainder     int
	roleSuffix    []byte
	contentSuffix []byte
	lastSuffix    []byte
	endSuffix     []byte
	usageSuffix   []byte
}

func newFrameTemplates(c config) frameTemplates {
	frameTokens := min(c.tokensPerFrame, c.outputTokens)
	if frameTokens <= 0 {
		frameTokens = 1
	}
	remainder := 0
	if c.outputTokens > 0 {
		remainder = c.outputTokens % frameTokens
	}
	contentStr := strings.Repeat("word ", frameTokens)
	lastStr := contentStr
	if remainder != 0 {
		lastStr = strings.Repeat("word ", remainder)
	}
	t := frameTemplates{
		frameTokens:   frameTokens,
		remainder:     remainder,
		roleSuffix:    []byte(`,"choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}` + "\n\n"),
		contentSuffix: []byte(`,"choices":[{"index":0,"delta":{"content":"` + contentStr + `"},"finish_reason":null}]}` + "\n\n"),
		lastSuffix:    []byte(`,"choices":[{"index":0,"delta":{"content":"` + lastStr + `"},"finish_reason":null}]}` + "\n\n"),
		endSuffix:     []byte(`,"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n"),
		usageSuffix: []byte(`,"choices":[],"usage":{"prompt_tokens":` + strconv.Itoa(c.inputTokens) +
			`,"completion_tokens":` + strconv.Itoa(c.outputTokens) +
			`,"total_tokens":` + strconv.Itoa(c.inputTokens+c.outputTokens) + `}}` + "\n\n"),
	}
	return t
}

// streamFrames stores all pre-encoded frames for one stream inside a single pooled backing buffer.
type streamFrames struct {
	buf      []byte
	role     []byte
	content  []byte
	last     []byte
	end      []byte
	usage    []byte
	hasUsage bool
}

// encodeAll builds either raw SSE frames (chunked=false, for net/http) or HTTP/1.1 chunked-encoded
// single frames (chunked=true, for the native engine, with HTTP response headers prepended to role).
func (f *streamFrames) encodeAll(t *frameTemplates, id int64, created int64, model string, includeUsage bool, chunked bool, closeConn bool) {
	f.buf = f.buf[:0]
	f.hasUsage = includeUsage

	// Build common prefix: `data: {"id":"chatcmpl-bench-<id>","object":"chat.completion.chunk","created":<created>,"model":"<escaped>"`
	var prefixBuf [256]byte
	prefix := prefixBuf[:0]
	prefix = append(prefix, `data: {"id":"chatcmpl-bench-`...)
	prefix = strconv.AppendInt(prefix, id, 10)
	prefix = append(prefix, `","object":"chat.completion.chunk","created":`...)
	prefix = strconv.AppendInt(prefix, created, 10)
	prefix = append(prefix, `,"model":`...)
	prefix = appendJSONString(prefix, model)

	header := httpSSEHeader
	if closeConn {
		header = httpSSEHeaderClose
	}

	maxSuffix := max(len(t.roleSuffix), len(t.contentSuffix), len(t.lastSuffix), len(t.endSuffix), len(t.usageSuffix))
	need := len(header) + (len(prefix)+maxSuffix+32)*5
	if cap(f.buf) < need {
		f.buf = make([]byte, 0, need)
	}

	appendFrame := func(suffix []byte, withHTTPHeader bool) []byte {
		start := len(f.buf)
		if chunked {
			if withHTTPHeader {
				f.buf = append(f.buf, header...)
			}
			frameLen := len(prefix) + len(suffix)
			f.buf = strconv.AppendInt(f.buf, int64(frameLen), 16)
			f.buf = append(f.buf, '\r', '\n')
			f.buf = append(f.buf, prefix...)
			f.buf = append(f.buf, suffix...)
			f.buf = append(f.buf, '\r', '\n')
		} else {
			f.buf = append(f.buf, prefix...)
			f.buf = append(f.buf, suffix...)
		}
		return f.buf[start:len(f.buf)]
	}

	f.role = appendFrame(t.roleSuffix, true)
	f.content = appendFrame(t.contentSuffix, false)
	if t.remainder != 0 {
		f.last = appendFrame(t.lastSuffix, false)
	} else {
		f.last = f.content
	}
	f.end = appendFrame(t.endSuffix, false)
	if includeUsage {
		f.usage = appendFrame(t.usageSuffix, false)
	} else {
		f.usage = nil
	}
}

const (
	httpSSEHeader      = "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nCache-Control: no-cache\r\nTransfer-Encoding: chunked\r\n\r\n"
	httpSSEHeaderClose = "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nCache-Control: no-cache\r\nConnection: close\r\nTransfer-Encoding: chunked\r\n\r\n"
)

// appendJSONString appends s as a valid JSON string literal (matching encoding/json escaping).
func appendJSONString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			if c >= 0x20 && c != '"' && c != '\\' && c != '<' && c != '>' && c != '&' {
				i++
				continue
			}
			if start < i {
				dst = append(dst, s[start:i]...)
			}
			switch c {
			case '"', '\\':
				dst = append(dst, '\\', c)
			case '\n':
				dst = append(dst, '\\', 'n')
			case '\r':
				dst = append(dst, '\\', 'r')
			case '\t':
				dst = append(dst, '\\', 't')
			default:
				const hex = "0123456789abcdef"
				dst = append(dst, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			if start < i {
				dst = append(dst, s[start:i]...)
			}
			dst = append(dst, `\ufffd`...)
			i++
			start = i
			continue
		}
		if r == '\u2028' || r == '\u2029' {
			if start < i {
				dst = append(dst, s[start:i]...)
			}
			dst = append(dst, `\u202`...)
			if r == '\u2028' {
				dst = append(dst, '8')
			} else {
				dst = append(dst, '9')
			}
			i += size
			start = i
			continue
		}
		i += size
	}
	if start < len(s) {
		dst = append(dst, s[start:]...)
	}
	dst = append(dst, '"')
	return dst
}
