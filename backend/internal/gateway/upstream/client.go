// Package upstream provides the high-concurrency HTTP transport, error classifier,
// and idle-frame-timeout body reader for upstream LLM provider calls.
package upstream

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type ErrorKind uint8

const (
	KindRetryable ErrorKind = iota + 1
	KindUpstreamClientError
	KindTimeout
	KindCanceled
)

// ClientError classifies upstream HTTP/network failures for retry and circuit-breaker decisions.
type ClientError struct {
	Kind       ErrorKind
	StatusCode int
	Body       []byte
	Cause      error
}

func (e *ClientError) Error() string {
	if e.StatusCode > 0 {
		return http.StatusText(e.StatusCode)
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "upstream error"
}

func (e *ClientError) Unwrap() error {
	return e.Cause
}

// IsRetryable reports whether failover to another route before writing response headers is permitted.
func (e *ClientError) IsRetryable() bool {
	return e.Kind == KindRetryable || e.Kind == KindTimeout
}

// CountsTowardHealth reports whether the error must trip the passive circuit breaker.
// 429 and 4xx client/semantic errors do NOT open the circuit breaker.
func (e *ClientError) CountsTowardHealth() bool {
	if e.Kind == KindCanceled || e.Kind == KindUpstreamClientError {
		return false
	}
	if e.StatusCode == http.StatusTooManyRequests {
		return false
	}
	return true
}

// Config controls high-concurrency HTTP/1.1 connection pooling and timeouts.
type Config struct {
	MaxConnsPerHost int
	HeaderTimeout   time.Duration
	IdleReadTimeout time.Duration
}

// Client wraps an http.Client tuned for thousands of concurrent streaming SSE connections.
type Client struct {
	HTTP            *http.Client
	IdleReadTimeout time.Duration
}

func NewClient(cfg Config) *Client {
	maxConns := cfg.MaxConnsPerHost
	if maxConns <= 0 {
		maxConns = 4096
	}
	hdrTimeout := cfg.HeaderTimeout
	if hdrTimeout <= 0 {
		hdrTimeout = 60 * time.Second
	}
	idleTimeout := cfg.IdleReadTimeout
	if idleTimeout <= 0 {
		idleTimeout = 120 * time.Second
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          8192,
		MaxIdleConnsPerHost:   2048,
		MaxConnsPerHost:       maxConns,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: hdrTimeout,
		DisableCompression:    true,
	}

	return &Client{
		HTTP: &http.Client{
			Transport: transport,
		},
		IdleReadTimeout: idleTimeout,
	}
}

// JoinEndpoint appends upstreamPath (/chat/completions, /responses, /messages) onto baseURL
// without duplicating /v1 prefixes.
func JoinEndpoint(baseURL, upstreamPath string) string {
	return strings.TrimRight(baseURL, "/") + upstreamPath
}

var ErrIdleReadTimeout = errors.New("upstream idle read timeout")

// ClassifyHTTPStatus maps a non-200 HTTP response into a structured ClientError.
func ClassifyHTTPStatus(statusCode int, body []byte) *ClientError {
	switch statusCode {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		529:
		return &ClientError{
			Kind:       KindRetryable,
			StatusCode: statusCode,
			Body:       body,
		}
	default:
		return &ClientError{
			Kind:       KindUpstreamClientError,
			StatusCode: statusCode,
			Body:       body,
		}
	}
}

// ClassifyTransportError distinguishes downstream cancellation, idle/header timeouts, and retryable I/O errors.
func ClassifyTransportError(parentCtx, reqCtx context.Context, err error) *ClientError {
	if errors.Is(context.Cause(reqCtx), ErrIdleReadTimeout) {
		return &ClientError{Kind: KindTimeout, Cause: err}
	}
	if parentCtx != nil && parentCtx.Err() != nil {
		return &ClientError{Kind: KindCanceled, Cause: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &ClientError{Kind: KindTimeout, Cause: err}
	}
	return &ClientError{Kind: KindRetryable, Cause: err}
}

// ReadWithIdleTimeout reads from body while resetting a single reusable idle timer
// around each Read call (no per-chunk goroutines or channel allocations).
func ReadWithIdleTimeout(
	reqCancel context.CancelCauseFunc,
	body io.ReadCloser,
	idleTimeout time.Duration,
	readBuf []byte,
	onChunk func([]byte) error,
) error {
	if len(readBuf) == 0 {
		readBuf = make([]byte, 8192)
	}
	timer := time.AfterFunc(idleTimeout, func() {
		reqCancel(ErrIdleReadTimeout)
	})
	defer timer.Stop()

	for {
		timer.Reset(idleTimeout)
		n, err := body.Read(readBuf)
		timer.Stop()

		if n > 0 {
			if cbErr := onChunk(readBuf[:n]); cbErr != nil {
				return cbErr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
