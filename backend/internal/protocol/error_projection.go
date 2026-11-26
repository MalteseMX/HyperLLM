package protocol

import (
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func DecodeError(p Protocol, statusCode int, body []byte) ErrorEnvelope {
	switch p {
	case ProtocolAnthropicMessages:
		return decodeAnthropicError(statusCode, body)
	default:
		return decodeOpenAIError(statusCode, body)
	}
}

func EncodeError(p Protocol, env ErrorEnvelope, dst []byte) (int, []byte, error) {
	status := env.StatusCode
	if status < 400 || status > 599 {
		status = 500
	}
	msg := env.Message
	if msg == "" {
		msg = "upstream request failed"
	}

	switch p {
	case ProtocolAnthropicMessages:
		if env.Misalignment != nil {
			return 0, nil, NewUnsupportedCapabilityError("OpenAI misalignment error details cannot be represented in anthropic_messages")
		}
		if env.AnthropicDetails == nil && (env.Param != "" || (env.Code != "" && env.Code != env.Type)) {
			return 0, nil, NewUnsupportedCapabilityError("OpenAI error code or param cannot be represented in anthropic_messages")
		}
		errType := anthropicErrorTypeForStatus(status, env.Type)
		dst = append(dst, `{"type":"error","error":{"type":`...)
		dst = jsonx.AppendEscapedJSONString(dst, errType)
		dst = append(dst, `,"message":`...)
		dst = jsonx.AppendEscapedJSONString(dst, msg)
		if env.AnthropicDetails != nil {
			dst = append(dst, `,"details":`...)
			dst = append(dst, env.AnthropicDetails...)
		}
		if env.RequestID != "" {
			dst = append(dst, '}')
			dst = append(dst, `,"request_id":`...)
			dst = jsonx.AppendEscapedJSONString(dst, env.RequestID)
			dst = append(dst, '}')
		} else {
			dst = append(dst, `}}`...)
		}
		return status, dst, nil
	default:
		if env.AnthropicDetails != nil || env.RequestID != "" {
			return 0, nil, NewUnsupportedCapabilityError("Anthropic error details cannot be represented in an OpenAI error envelope")
		}
		errType := env.Type
		if errType == "" {
			errType = openAIErrorTypeForStatus(status)
		}
		dst = append(dst, `{"error":{"message":`...)
		dst = jsonx.AppendEscapedJSONString(dst, msg)
		dst = append(dst, `,"type":`...)
		dst = jsonx.AppendEscapedJSONString(dst, errType)
		dst = append(dst, `,"param":`...)
		if env.Param == "" {
			dst = append(dst, "null"...)
		} else {
			dst = jsonx.AppendEscapedJSONString(dst, env.Param)
		}
		dst = append(dst, `,"code":`...)
		if env.Code == "" {
			dst = append(dst, "null"...)
		} else {
			dst = jsonx.AppendEscapedJSONString(dst, env.Code)
		}
		if env.Misalignment != nil {
			dst = append(dst, `,"misalignment":`...)
			dst = append(dst, env.Misalignment...)
		}
		dst = append(dst, `}}`...)
		return status, dst, nil
	}
}

func decodeOpenAIError(statusCode int, body []byte) ErrorEnvelope {
	env := ErrorEnvelope{
		StatusCode: statusCode,
		Type:       openAIErrorTypeForStatus(statusCode),
		Message:    strings.TrimSpace(string(body)),
	}
	cur := jsonx.NewCursor(body)
	if err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "error":
			return decodeOpenAIErrorFields(&cur, &env)
		case "message", "type", "param", "code", "misalignment":
			return decodeOpenAIErrorField(&cur, &env, string(key))
		}
		return cur.SkipValue()
	}); err != nil {
		return env
	}
	return env
}

func decodeOpenAIErrorFields(cur *jsonx.Cursor, env *ErrorEnvelope) error {
	return cur.ReadObject(func(key []byte) error {
		return decodeOpenAIErrorField(cur, env, string(key))
	})
}

func decodeOpenAIErrorField(cur *jsonx.Cursor, env *ErrorEnvelope, field string) error {
	if field == "misalignment" {
		if cur.TryConsumeNull() {
			return nil
		}
		raw, err := cur.ReadRawValue()
		if err == nil {
			env.Misalignment = raw
		}
		return err
	}
	if field != "message" && cur.TryConsumeNull() {
		return nil
	}
	value, err := cur.ReadString()
	if err != nil {
		return cur.SkipValue()
	}
	switch field {
	case "message":
		env.Message = value
	case "type":
		env.Type = value
	case "param":
		env.Param = value
	case "code":
		env.Code = value
	}
	return nil
}

func decodeAnthropicError(statusCode int, body []byte) ErrorEnvelope {
	env := ErrorEnvelope{
		StatusCode: statusCode,
		Type:       anthropicErrorTypeForStatus(statusCode, ""),
		Message:    strings.TrimSpace(string(body)),
	}
	cur := jsonx.NewCursor(body)
	_ = cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "request_id":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadString()
			if e == nil {
				env.RequestID = v
			}
			return e
		case "error":
			return cur.ReadObject(func(ek []byte) error {
				switch string(ek) {
				case "type":
					v, e := cur.ReadString()
					if e == nil {
						env.Type = v
						env.Code = v
					}
					return e
				case "message":
					v, e := cur.ReadString()
					if e == nil {
						env.Message = v
					}
					return e
				case "details":
					if cur.TryConsumeNull() {
						return nil
					}
					raw, e := cur.ReadRawValue()
					if e == nil {
						env.AnthropicDetails = raw
						if code := anthropicErrorCodeFromDetails(raw); code != "" {
							env.Code = code
						}
					}
					return e
				default:
					return cur.SkipValue()
				}
			})
		default:
			return cur.SkipValue()
		}
	})
	return env
}

func anthropicErrorCodeFromDetails(raw []byte) string {
	cur := jsonx.NewCursor(raw)
	first, ok := cur.Peek()
	if !ok || first != '{' {
		return ""
	}
	var code string
	_ = cur.ReadObject(func(key []byte) error {
		if string(key) != "error_code" {
			return cur.SkipValue()
		}
		value, err := cur.ReadString()
		if err == nil {
			code = value
		}
		return err
	})
	return code
}

func openAIErrorTypeForStatus(status int) string {
	switch status {
	case 400, 422:
		return "invalid_request_error"
	case 401:
		return "authentication_error"
	case 403:
		return "permission_error"
	case 429:
		return "rate_limit_error"
	default:
		return "server_error"
	}
}

func anthropicErrorTypeForStatus(status int, existing string) string {
	if existing != "" {
		return existing
	}
	switch status {
	case 400, 422:
		return "invalid_request_error"
	case 401:
		return "authentication_error"
	case 403:
		return "permission_error"
	case 404:
		return "not_found_error"
	case 429:
		return "rate_limit_error"
	case 529:
		return "overloaded_error"
	default:
		return "api_error"
	}
}
