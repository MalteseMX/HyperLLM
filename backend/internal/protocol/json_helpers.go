package protocol

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func appendDataURL(dst []byte, m MediaSource) []byte {
	if m.Kind == MediaURL {
		return jsonx.AppendEscapedJSONString(dst, m.URL)
	}
	dst = append(dst, `"data:`...)
	dst = append(dst, m.MIMEType...)
	dst = append(dst, `;base64,`...)
	dst = append(dst, m.Data...)
	dst = append(dst, '"')
	return dst
}

func parseDataOrRemoteURL(u string) MediaSource {
	if strings.HasPrefix(u, "data:") {
		if meta, payload, ok := strings.Cut(u[len("data:"):], ";base64,"); ok && meta != "" {
			return MediaSource{
				Kind:     MediaBase64,
				MIMEType: meta,
				Data:     payload,
			}
		}
	}
	return MediaSource{Kind: MediaURL, URL: u}
}

func appendToolArgumentsJSONString(dst []byte, args []byte) []byte {
	if args == nil {
		return append(dst, `"{}"`...)
	}
	return jsonx.AppendEscapedJSONString(dst, string(args))
}

func parseJSONObjectBytes(raw []byte) ([]byte, error) {
	if raw == nil {
		return []byte(`{}`), nil
	}
	cur := jsonx.NewCursor(raw)
	b, ok := cur.Peek()
	if !ok || b != '{' {
		return nil, NewInvalidRequestError("expected JSON object", "arguments")
	}
	obj, err := cur.ReadRawValue()
	if err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("invalid JSON object: %v", err), "arguments")
	}
	if err := cur.ExpectEOF(); err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("trailing data in JSON object: %v", err), "arguments")
	}
	return obj, nil
}

func readRawJSONObject(cur *jsonx.Cursor, field string) ([]byte, error) {
	if cur.TryConsumeNull() {
		return nil, nil
	}
	raw, err := cur.ReadRawValue()
	if err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("invalid JSON object: %v", err), field)
	}
	objCur := jsonx.NewCursor(raw)
	first, ok := objCur.Peek()
	if !ok || first != '{' {
		return nil, NewInvalidRequestError("expected JSON object", field)
	}
	return raw, nil
}

func appendRawJSONObjectField(dst []byte, comma *bool, name string, raw []byte) ([]byte, error) {
	if raw == nil {
		return dst, nil
	}
	obj, err := parseJSONObjectBytes(raw)
	if err != nil {
		return nil, err
	}
	dst = commaPrefix(dst, comma)
	dst = jsonx.AppendEscapedJSONString(dst, name)
	dst = append(dst, ':')
	dst = append(dst, obj...)
	return dst, nil
}

func appendRawJSONField(dst []byte, comma *bool, name string, raw []byte) ([]byte, error) {
	if raw == nil {
		return dst, nil
	}
	cur := jsonx.NewCursor(raw)
	value, err := cur.ReadRawValue()
	if err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("invalid JSON value: %v", err), name)
	}
	if err := cur.ExpectEOF(); err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("trailing data in JSON value: %v", err), name)
	}
	dst = commaPrefix(dst, comma)
	dst = jsonx.AppendEscapedJSONString(dst, name)
	dst = append(dst, ':')
	dst = append(dst, value...)
	return dst, nil
}

func appendTextOnlyResult(dst []byte, b ContentBlock) []byte {
	if len(b.SubBlocks) == 0 {
		return append(dst, `""`...)
	}
	if len(b.SubBlocks) == 1 && b.SubBlocks[0].Type == ContentText {
		return b.SubBlocks[0].Text.WriteJSONString(dst)
	}
	allText := true
	for _, sub := range b.SubBlocks {
		if sub.Type != ContentText {
			allText = false
			break
		}
	}
	if allText {
		segs := make([]RawText, 0, len(b.SubBlocks))
		for _, sub := range b.SubBlocks {
			segs = append(segs, sub.Text)
		}
		return jsonx.WriteConcatJSONString(dst, segs...)
	}
	var sb strings.Builder
	for _, sub := range b.SubBlocks {
		if sub.Type == ContentText {
			sb.WriteString(sub.Text.String())
		}
	}
	return jsonx.AppendEscapedJSONString(dst, sb.String())
}

func appendOptionalFloatField(dst []byte, comma *bool, name string, val *float64) []byte {
	if val == nil {
		return dst
	}
	if *comma {
		dst = append(dst, ',')
	}
	*comma = true
	dst = append(dst, '"')
	dst = append(dst, name...)
	dst = append(dst, `":`...)
	return strconv.AppendFloat(dst, *val, 'g', -1, 64)
}

func appendOptionalIntField(dst []byte, comma *bool, name string, val *int) []byte {
	if val == nil {
		return dst
	}
	if *comma {
		dst = append(dst, ',')
	}
	*comma = true
	dst = append(dst, '"')
	dst = append(dst, name...)
	dst = append(dst, `":`...)
	return strconv.AppendInt(dst, int64(*val), 10)
}

func appendOptionalBoolField(dst []byte, comma *bool, name string, val *bool) []byte {
	if val == nil {
		return dst
	}
	if *comma {
		dst = append(dst, ',')
	}
	*comma = true
	dst = append(dst, '"')
	dst = append(dst, name...)
	dst = append(dst, `":`...)
	return strconv.AppendBool(dst, *val)
}

func commaPrefix(dst []byte, comma *bool) []byte {
	if *comma {
		return append(dst, ',')
	}
	*comma = true
	return dst
}
