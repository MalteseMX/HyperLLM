package protocol

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidRequest        = errors.New("invalid request")
	ErrUnsupportedCapability = errors.New("unsupported capability")
	ErrProtocolViolation     = errors.New("upstream protocol violation")
)

// Error captures protocol parsing, conversion, or capability validation failures.
type Error struct {
	Kind    error
	Code    string
	Message string
	Param   string
}

func (e *Error) Error() string {
	if e.Param != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Param)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error {
	return e.Kind
}

func NewInvalidRequestError(message, param string) error {
	return &Error{
		Kind:    ErrInvalidRequest,
		Code:    "invalid_request",
		Message: message,
		Param:   param,
	}
}

func NewUnsupportedCapabilityError(message string) error {
	return &Error{
		Kind:    ErrUnsupportedCapability,
		Code:    "unsupported_capability",
		Message: message,
	}
}

func NewProtocolViolationError(message string) error {
	return &Error{
		Kind:    ErrProtocolViolation,
		Code:    "protocol_violation",
		Message: message,
	}
}
