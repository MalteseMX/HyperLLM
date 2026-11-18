// Package ginx contains Gin control-plane response envelopes, validator setup,
// and common middleware. It must never be imported by the data-plane gateway.
package ginx

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/httpserver"
)

type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type APIEnvelope[T any] struct {
	Code      string       `json:"code"`
	Message   string       `json:"message"`
	Data      T            `json:"data"`
	Errors    []FieldError `json:"errors"`
	RequestID string       `json:"request_id"`
}

type PageResult[T any] struct {
	Items   []T  `json:"items"`
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"has_more"`
}

func OK[T any](c *gin.Context, status int, data T) {
	c.JSON(status, APIEnvelope[T]{
		Code:      "ok",
		Message:   "ok",
		Data:      data,
		Errors:    []FieldError{},
		RequestID: httpserver.RequestID(c.Request.Context()),
	})
}

func WriteError(c *gin.Context, status int, code, message string, fieldErrors ...FieldError) {
	if fieldErrors == nil {
		fieldErrors = []FieldError{}
	}
	c.AbortWithStatusJSON(status, APIEnvelope[any]{
		Code:      code,
		Message:   message,
		Data:      nil,
		Errors:    fieldErrors,
		RequestID: httpserver.RequestID(c.Request.Context()),
	})
}

func BindError(c *gin.Context, err error) {
	var validationErrors validator.ValidationErrors
	if errors.As(err, &validationErrors) {
		fields := make([]FieldError, 0, len(validationErrors))
		for _, fieldErr := range validationErrors {
			fields = append(fields, FieldError{
				Field:   fieldErr.Field(),
				Code:    fieldErr.Tag(),
				Message: fieldErr.Field() + " failed validation: " + fieldErr.Tag(),
			})
		}
		WriteError(c, http.StatusBadRequest, "validation_failed", "request validation failed", fields...)
		return
	}
	WriteError(c, http.StatusBadRequest, "validation_failed", "invalid request payload")
}

// WriteDomainError maps domain sentinel errors to standard control-plane HTTP responses.
func WriteDomainError(c *gin.Context, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, domain.ErrValidation):
		WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
	case errors.Is(err, domain.ErrUnauthenticated):
		WriteError(c, http.StatusUnauthorized, "unauthenticated", err.Error())
	case errors.Is(err, domain.ErrForbidden):
		WriteError(c, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, domain.ErrNotFound):
		WriteError(c, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, domain.ErrConflict):
		WriteError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, domain.ErrUnprocessable):
		WriteError(c, http.StatusUnprocessableEntity, "unprocessable_entity", err.Error())
	case errors.Is(err, domain.ErrSecondFactorRequired):
		WriteError(c, http.StatusPreconditionRequired, "second_factor_required", err.Error())
	case errors.Is(err, domain.ErrServiceUnavailable), errors.Is(err, domain.ErrOverloaded):
		WriteError(c, http.StatusServiceUnavailable, "service_unavailable", err.Error())
	default:
		if logger != nil {
			logger.ErrorContext(c.Request.Context(), "internal control-plane error",
				"request_id", httpserver.RequestID(c.Request.Context()),
				"error", err,
			)
		}
		WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func ParseUUIDParam(c *gin.Context, paramName string) (uuid.UUID, bool) {
	raw := strings.TrimSpace(c.Param(paramName))
	id, err := uuid.Parse(raw)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "validation_failed", "invalid uuid parameter", FieldError{
			Field:   paramName,
			Code:    "uuid",
			Message: paramName + " must be a valid UUID",
		})
		return uuid.Nil, false
	}
	return id, true
}

func ParsePagination(c *gin.Context) (limit, offset int, ok bool) {
	limit = 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 || v > 200 {
			WriteError(c, http.StatusBadRequest, "validation_failed", "invalid pagination limit", FieldError{
				Field:   "limit",
				Code:    "range",
				Message: "limit must be between 1 and 200",
			})
			return 0, 0, false
		}
		limit = v
	}

	offset = 0
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			WriteError(c, http.StatusBadRequest, "validation_failed", "invalid pagination offset", FieldError{
				Field:   "offset",
				Code:    "min",
				Message: "offset must be >= 0",
			})
			return 0, 0, false
		}
		offset = v
	}
	return limit, offset, true
}

// ClientIP extracts a valid IPv4/IPv6 address from X-Forwarded-For or RemoteAddr.
func ClientIP(r *http.Request) *netip.Addr {
	if r == nil {
		return nil
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if addr, err := netip.ParseAddr(strings.TrimSpace(first)); err == nil {
			return &addr
		}
	}
	host := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return &addr
	}
	return nil
}

// ExtractBearerToken extracts a Bearer token case-insensitively from Authorization.
func ExtractBearerToken(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authz) < 7 || !strings.EqualFold(authz[:7], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(authz[7:])
	if token == "" {
		return "", false
	}
	return token, true
}

func notFound(c *gin.Context) {
	WriteError(c, http.StatusNotFound, "not_found", "resource not found")
}
