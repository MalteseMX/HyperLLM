package protocol

import (
	"bytes"
)

const MaxSSEBufferBytes = 64 << 10 // 64 KiB cap before shrinking buffers back to initial size

// FrameConsumer receives one complete SSE event frame (slices are only valid for the call duration).
type FrameConsumer func(event []byte, data []byte) error

// SseDecoder incrementally decodes UTF-8 SSE byte chunks with zero allocations on
// single-packet single-data-line frames and guards against unbounded long-stream buffers.
type SseDecoder struct {
	utf8Remaining uint8
	utf8MinNext   byte
	utf8MaxNext   byte
	lastWasCR     bool

	lineBuf    []byte
	eventBuf   []byte
	dataBuf    []byte
	pendingRaw []byte
	hasData    bool
}

func NewSseDecoder() *SseDecoder {
	return &SseDecoder{
		lineBuf:  make([]byte, 0, 1024),
		eventBuf: make([]byte, 0, 64),
		dataBuf:  make([]byte, 0, 1024),
	}
}

// Feed validates UTF-8 across chunk boundaries, parses SSE lines (\n, \r, \r\n),
// and invokes consumer immediately for each completed blank-line frame.
func (d *SseDecoder) Feed(chunk []byte, consumer FrameConsumer) error {
	if len(chunk) == 0 {
		return nil
	}
	if err := d.validateUTF8Chunk(chunk); err != nil {
		return err
	}

	i := 0
	if d.lastWasCR {
		d.lastWasCR = false
		if chunk[0] == '\n' {
			i = 1
		}
	}

	for i < len(chunk) {
		relCR := bytes.IndexByte(chunk[i:], '\r')
		relLF := bytes.IndexByte(chunk[i:], '\n')
		sepRel := -1
		sepLen := 0
		isTrailingCR := false

		switch {
		case relCR >= 0 && (relLF < 0 || relCR < relLF):
			sepRel = relCR
			if i+relCR+1 < len(chunk) {
				if chunk[i+relCR+1] == '\n' {
					sepLen = 2
				} else {
					sepLen = 1
				}
			} else {
				sepLen = 1
				isTrailingCR = true
			}
		case relLF >= 0:
			sepRel = relLF
			sepLen = 1
		}

		if sepRel < 0 {
			// No line terminator in remaining bytes; persist any zero-copy pendingData slice first.
			if d.pendingRaw != nil {
				d.dataBuf = append(d.dataBuf[:0], d.pendingRaw...)
				d.pendingRaw = nil
			}
			d.lineBuf = append(d.lineBuf, chunk[i:]...)
			if len(d.lineBuf) > 16<<20 {
				return NewProtocolViolationError("SSE line exceeded maximum allowed length")
			}
			break
		}

		var line []byte
		if len(d.lineBuf) > 0 {
			d.lineBuf = append(d.lineBuf, chunk[i:i+sepRel]...)
			line = d.lineBuf
		} else {
			line = chunk[i : i+sepRel]
		}

		if err := d.handleLine(line, consumer); err != nil {
			return err
		}
		d.lineBuf = d.lineBuf[:0]
		if cap(d.lineBuf) > MaxSSEBufferBytes && len(line) == 0 {
			d.lineBuf = make([]byte, 0, 1024)
		}

		i += sepRel + sepLen
		if isTrailingCR {
			d.lastWasCR = true
		}
	}

	// If chunk ended with a zero-copy pendingRaw slice pointing into chunk, promote to dataBuf before returning.
	if d.pendingRaw != nil {
		d.dataBuf = append(d.dataBuf[:0], d.pendingRaw...)
		d.pendingRaw = nil
	}
	return nil
}

// Finish verifies there is no truncated multi-byte UTF-8 sequence at stream EOF.
func (d *SseDecoder) Finish() error {
	if d.utf8Remaining != 0 {
		return NewProtocolViolationError("truncated UTF-8 byte sequence at SSE EOF")
	}
	return nil
}

func (d *SseDecoder) handleLine(line []byte, consumer FrameConsumer) error {
	if len(line) == 0 {
		return d.dispatch(consumer)
	}
	if line[0] == ':' {
		return nil
	}
	colon := bytes.IndexByte(line, ':')
	var field, val []byte
	if colon < 0 {
		field = line
	} else {
		field = line[:colon]
		val = line[colon+1:]
		if len(val) > 0 && val[0] == ' ' {
			val = val[1:]
		}
	}

	switch string(field) {
	case "event":
		d.eventBuf = append(d.eventBuf[:0], val...)
	case "data":
		if !d.hasData {
			d.hasData = true
			if len(d.lineBuf) == 0 {
				// Fast path: single line pointing directly into current chunk while awaiting empty line.
				d.pendingRaw = val
			} else {
				d.dataBuf = append(d.dataBuf[:0], val...)
			}
		} else {
			if d.pendingRaw != nil {
				d.dataBuf = append(d.dataBuf[:0], d.pendingRaw...)
				d.pendingRaw = nil
			}
			d.dataBuf = append(d.dataBuf, '\n')
			d.dataBuf = append(d.dataBuf, val...)
		}
	case "id", "retry":
		// Accepted per SSE spec, unused for upstream event conversion.
	}
	return nil
}

func (d *SseDecoder) dispatch(consumer FrameConsumer) error {
	if !d.hasData {
		d.eventBuf = d.eventBuf[:0]
		return nil
	}
	data := d.pendingRaw
	if data == nil {
		data = d.dataBuf
	}
	err := consumer(d.eventBuf, data)

	d.eventBuf = d.eventBuf[:0]
	d.dataBuf = d.dataBuf[:0]
	d.pendingRaw = nil
	d.hasData = false

	if cap(d.lineBuf) > MaxSSEBufferBytes {
		d.lineBuf = make([]byte, 0, 1024)
	}
	if cap(d.dataBuf) > MaxSSEBufferBytes {
		d.dataBuf = make([]byte, 0, 1024)
	}
	return err
}

func (d *SseDecoder) validateUTF8Chunk(chunk []byte) error {
	for _, b := range chunk {
		if d.utf8Remaining == 0 {
			if b < 0x80 {
				continue
			}
			switch {
			case b >= 0xC2 && b <= 0xDF:
				d.utf8Remaining = 1
				d.utf8MinNext = 0x80
				d.utf8MaxNext = 0xBF
			case b == 0xE0:
				d.utf8Remaining = 2
				d.utf8MinNext = 0xA0
				d.utf8MaxNext = 0xBF
			case (b >= 0xE1 && b <= 0xEC) || (b >= 0xEE && b <= 0xEF):
				d.utf8Remaining = 2
				d.utf8MinNext = 0x80
				d.utf8MaxNext = 0xBF
			case b == 0xED:
				d.utf8Remaining = 2
				d.utf8MinNext = 0x80
				d.utf8MaxNext = 0x9F
			case b == 0xF0:
				d.utf8Remaining = 3
				d.utf8MinNext = 0x90
				d.utf8MaxNext = 0xBF
			case b >= 0xF1 && b <= 0xF3:
				d.utf8Remaining = 3
				d.utf8MinNext = 0x80
				d.utf8MaxNext = 0xBF
			case b == 0xF4:
				d.utf8Remaining = 3
				d.utf8MinNext = 0x80
				d.utf8MaxNext = 0x8F
			default:
				return NewProtocolViolationError("invalid UTF-8 lead byte in SSE stream")
			}
			continue
		}

		if b < d.utf8MinNext || b > d.utf8MaxNext {
			return NewProtocolViolationError("invalid UTF-8 continuation byte in SSE stream")
		}
		d.utf8Remaining--
		d.utf8MinNext = 0x80
		d.utf8MaxNext = 0xBF
	}
	return nil
}

// Pre-compiled static SSE frame prefixes and terminators.
var (
	FrameOpenAIDataPrefix = []byte("data: ")
	FrameOpenAIDone       = []byte("data: [DONE]\n\n")
	FrameEventPrefix      = []byte("event: ")
	FrameDataLineSep      = []byte("\ndata: ")
	FrameTerminator       = []byte("\n\n")
)

// AppendSSEDataFrame writes `data: <payload>\n\n` into dst.
func AppendSSEDataFrame(dst, payload []byte) []byte {
	dst = append(dst, FrameOpenAIDataPrefix...)
	dst = append(dst, payload...)
	return append(dst, FrameTerminator...)
}

// AppendSSENamedFrame writes `event: <name>\ndata: <payload>\n\n` into dst.
func AppendSSENamedFrame(dst []byte, eventName string, payload []byte) []byte {
	dst = append(dst, FrameEventPrefix...)
	dst = append(dst, eventName...)
	dst = append(dst, FrameDataLineSep...)
	dst = append(dst, payload...)
	return append(dst, FrameTerminator...)
}
