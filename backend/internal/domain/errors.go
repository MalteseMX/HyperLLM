package domain

import "errors"

// Sentinel errors mapped by transport adapters to protocol/HTTP error codes.
var (
	ErrValidation           = errors.New("validation failed")
	ErrUnauthenticated      = errors.New("unauthenticated")
	ErrInsufficientBalance  = errors.New("insufficient balance")
	ErrForbidden            = errors.New("forbidden")
	ErrNotFound             = errors.New("not found")
	ErrConflict             = errors.New("conflict")
	ErrUnprocessable        = errors.New("unprocessable entity")
	ErrSecondFactorRequired = errors.New("second factor required")
	ErrServiceUnavailable   = errors.New("service unavailable")
	ErrOverloaded           = errors.New("overloaded")
)

// Error pairs a sentinel kind with a safe client-facing message.
type Error struct {
	Kind    error
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Kind != nil {
		return e.Kind.Error()
	}
	return "domain error"
}

func (e *Error) Unwrap() error {
	if e.Cause != nil {
		return e.Cause
	}
	return e.Kind
}

func (e *Error) Is(target error) bool {
	return errors.Is(e.Kind, target)
}

// NewError builds a domain error wrapping kind with a safe external message.
func NewError(kind error, message string) error {
	return &Error{Kind: kind, Message: message}
}

// WrapError builds a domain error wrapping both kind and an underlying cause.
func WrapError(kind error, message string, cause error) error {
	return &Error{Kind: kind, Message: message, Cause: cause}
}
