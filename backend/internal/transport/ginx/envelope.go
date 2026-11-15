// Package ginx contains Gin control-plane response envelopes, validator setup,
// and common middleware. It must never be imported by the data-plane gateway.
package ginx

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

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

func notFound(c *gin.Context) {
	WriteError(c, http.StatusNotFound, "not_found", "resource not found")
}
