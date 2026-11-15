package ginx

import (
	"log/slog"
	"net/http"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"github.com/MalteseMX/HyperLLM/backend/internal/transport/httpserver"
)

var validatorOnce sync.Once

func registerValidatorTagNames() {
	validatorOnce.Do(func() {
		engine, ok := binding.Validator.Engine().(*validator.Validate)
		if !ok {
			return
		}
		engine.RegisterTagNameFunc(func(field reflect.StructField) string {
			for _, tagKey := range []string{"json", "form", "uri"} {
				name := strings.SplitN(field.Tag.Get(tagKey), ",", 2)[0]
				if name != "" && name != "-" {
					return name
				}
			}
			return field.Name
		})
	})
}

func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		request, err := httpserver.RequestWithID(c.Request)
		if err != nil {
			WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
			return
		}
		c.Request = request
		c.Header("X-Request-Id", httpserver.RequestID(request.Context()))
		c.Next()
	}
}

func SlogAccessMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		logger.InfoContext(c.Request.Context(), "http request",
			"request_id", httpserver.RequestID(c.Request.Context()),
			"method", c.Request.Method,
			"route", c.FullPath(),
			"status", c.Writer.Status(),
			"duration_ms", time.Since(started).Milliseconds(),
		)
	}
}

func EnvelopeRecoveryMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.ErrorContext(c.Request.Context(), "http handler panicked",
					"request_id", httpserver.RequestID(c.Request.Context()),
					"stack", string(debug.Stack()),
				)
				c.Abort()
				if !c.Writer.Written() {
					WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
				}
			}
		}()
		c.Next()
	}
}

func NewRouter(logger *slog.Logger) *gin.Engine {
	registerValidatorTagNames()
	router := gin.New()
	router.Use(RequestIDMiddleware(), SlogAccessMiddleware(logger), EnvelopeRecoveryMiddleware(logger))
	router.NoRoute(notFound)
	return router
}
