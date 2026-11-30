package searqon

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Error represents an error returned by the Searqon SDK or server.
type Error interface {
	error
	StatusCode() int
	ErrorCode() string
}

// APIError represents an HTTP error response returned by the Searqon server.
type APIError struct {
	StatusCodeVal int    `json:"status_code"`
	Code          string `json:"code"`
	Message       string `json:"message"`
	Details       any    `json:"details,omitempty"`
	Retryable     bool   `json:"retryable"`
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("[%d %s] %s", e.StatusCodeVal, e.Code, e.Message)
	}
	return fmt.Sprintf("[%d] %s", e.StatusCodeVal, e.Message)
}

func (e *APIError) StatusCode() int {
	return e.StatusCodeVal
}

func (e *APIError) ErrorCode() string {
	return e.Code
}

// RateLimitError represents an HTTP 429 Too Many Requests response.
type RateLimitError struct {
	APIError
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	base := e.APIError.Error()
	if e.RetryAfter > 0 {
		return fmt.Sprintf("%s (retry after: %s)", base, e.RetryAfter)
	}
	return base
}

// BlockedError represents a request blocked by anti-bot protections, Cloudflare, CAPTCHA, or auth.
type BlockedError struct {
	APIError
}

func (e *BlockedError) Error() string {
	return e.APIError.Error()
}

// ConnectionError represents a network dial failure, connection drop, or context cancellation.
type ConnectionError struct {
	Err     error
	Message string
}

func (e *ConnectionError) Error() string {
	if e.Err != nil && e.Message != "" {
		return fmt.Sprintf("connection error: %s: %v", e.Message, e.Err)
	}
	if e.Err != nil {
		return fmt.Sprintf("connection error: %v", e.Err)
	}
	return fmt.Sprintf("connection error: %s", e.Message)
}

func (e *ConnectionError) Unwrap() error {
	return e.Err
}

func (e *ConnectionError) StatusCode() int {
	return 0
}

func (e *ConnectionError) ErrorCode() string {
	return "CONNECTION_ERROR"
}

// IsRateLimit reports whether the provided error represents a rate limit (HTTP 429).
func IsRateLimit(err error) bool {
	if err == nil {
		return false
	}
	var rle *RateLimitError
	if errors.As(err, &rle) {
		return true
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.StatusCodeVal == 429 || strings.EqualFold(ae.Code, "RATE_LIMITED")
	}
	return false
}

// IsBlocked reports whether the provided error represents an anti-bot block, CAPTCHA, or authorization rejection.
func IsBlocked(err error) bool {
	if err == nil {
		return false
	}
	var be *BlockedError
	if errors.As(err, &be) {
		return true
	}
	var ae *APIError
	if errors.As(err, &ae) {
		if ae.StatusCodeVal == 401 || ae.StatusCodeVal == 403 {
			return true
		}
		upper := strings.ToUpper(ae.Code)
		if strings.Contains(upper, "BLOCKED") || strings.Contains(upper, "BOT_DETECTED") || strings.Contains(upper, "CAPTCHA") {
			return true
		}
	}
	return false
}

// IsConnectionError reports whether the provided error represents a network or connectivity failure.
func IsConnectionError(err error) bool {
	if err == nil {
		return false
	}
	var ce *ConnectionError
	return errors.As(err, &ce)
}

// IsAPIError reports whether the provided error is an APIError or wraps one.
func IsAPIError(err error) bool {
	if err == nil {
		return false
	}
	var ae *APIError
	return errors.As(err, &ae)
}
