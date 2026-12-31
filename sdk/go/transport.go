package searqon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxErrorMessageLength = 1000

// apiEnvelope represents the standard Searqon API response envelope header.
type apiEnvelope struct {
	Success *bool           `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   any             `json:"error"`
}

// rawErrorResponse handles various error formats returned by proxies, frameworks, or Searqon.
type rawErrorResponse struct {
	Success   *bool           `json:"success"`
	Error     any             `json:"error"`
	Message   string          `json:"message"`
	ErrorCode string          `json:"error_code"`
	ErrorType string          `json:"error_type"`
	Type      string          `json:"type"`
	Retryable *bool           `json:"retryable"`
	Details   any             `json:"details"`
}

// doRequest sends an HTTP request, handles headers and auth, parses errors,
// and unwraps the response payload into *T.
func doRequest[T any](ctx context.Context, c *Client, method, endpoint string, payload any, headers map[string]string) (*T, error) {
	respBody, resp, err := doRequestRaw(ctx, c, method, endpoint, payload, headers)
	if err != nil {
		return nil, err
	}

	if len(respBody) == 0 {
		var zero T
		return &zero, nil
	}

	// 1. First attempt: Standard Searqon envelope unwrapping
	var env apiEnvelope
	if err := json.Unmarshal(respBody, &env); err == nil && env.Success != nil {
		if !*env.Success {
			var hdr http.Header
			if resp != nil {
				hdr = resp.Header
			}
			return nil, parseHTTPError(http.StatusOK, respBody, hdr)
		}
		if len(env.Data) == 0 || string(bytes.TrimSpace(env.Data)) == "null" {
			var zero T
			return &zero, nil
		}
		var target T
		if err := json.Unmarshal(env.Data, &target); err == nil {
			return &target, nil
		}
	}

	// 2. Second attempt: Direct unmarshaling without envelope
	var target T
	if err := json.Unmarshal(respBody, &target); err == nil {
		return &target, nil
	}

	return nil, &APIError{
		StatusCodeVal: http.StatusOK,
		Code:          "INVALID_JSON",
		Message:       fmt.Sprintf("failed to decode response into target type: %s", truncateString(string(respBody), 200)),
	}
}

// doRequestRaw performs the raw HTTP exchange, returning the body bytes and *http.Response.
// It maps non-2xx status codes into typed SDK errors.
func doRequestRaw(ctx context.Context, c *Client, method, endpoint string, payload any, headers map[string]string) ([]byte, *http.Response, error) {
	if c == nil {
		return nil, nil, &ConnectionError{Message: "client is nil"}
	}

	path := endpoint
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	fullURL := c.baseURL + path

	var bodyReader io.Reader
	if payload != nil {
		buf, err := json.Marshal(payload)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to marshal request payload: %w", err)
		}
		bodyReader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, nil, &ConnectionError{Err: err, Message: "failed to construct HTTP request"}
	}

	// Set standard headers
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if c.searxngURL != "" {
		req.Header.Set("X-Searxng-URL", c.searxngURL)
	}

	// Apply custom/override headers
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}

	httpClient := c.httpClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx != nil && ctx.Err() != nil {
			return nil, nil, &ConnectionError{Err: ctx.Err(), Message: "request context canceled or timed out"}
		}
		return nil, nil, &ConnectionError{Err: err, Message: "request execution failed"}
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp, &ConnectionError{Err: err, Message: "failed to read response body"}
	}

	// Check HTTP status code
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp, parseHTTPError(resp.StatusCode, bodyBytes, resp.Header)
	}

	return bodyBytes, resp, nil
}

// parseHTTPError parses error bodies (JSON or HTML) and returns the corresponding typed error.
func parseHTTPError(statusCode int, body []byte, headers http.Header) error {
	msg := fmt.Sprintf("HTTP %d", statusCode)
	code := ""
	var details any
	retryable := statusCode == http.StatusTooManyRequests ||
		statusCode == http.StatusServiceUnavailable ||
		statusCode == http.StatusGatewayTimeout

	var retryAfter time.Duration
	if raStr := headers.Get("Retry-After"); raStr != "" {
		if sec, err := strconv.Atoi(raStr); err == nil && sec > 0 {
			retryAfter = time.Duration(sec) * time.Second
		}
	}

	retryableSet := false
	if len(body) > 0 {
		var raw rawErrorResponse
		if err := json.Unmarshal(body, &raw); err == nil {
			details = raw.Details
			if raw.Retryable != nil {
				retryable = *raw.Retryable
				retryableSet = true
			}

			if raw.ErrorCode != "" {
				code = raw.ErrorCode
			} else if raw.ErrorType != "" {
				code = raw.ErrorType
			} else if raw.Type != "" {
				code = raw.Type
			}

			if raw.Message != "" {
				msg = raw.Message
			}

			// Handle `error` field whether it is a string or an object
			if raw.Error != nil {
				switch errVal := raw.Error.(type) {
				case string:
					if msg == fmt.Sprintf("HTTP %d", statusCode) || msg == "" {
						msg = errVal
					}
					if code == "" {
						code = errVal
					}
				case map[string]any:
					if c, ok := errVal["code"].(string); ok && c != "" {
						code = c
					} else if ec, ok := errVal["error_code"].(string); ok && ec != "" {
						code = ec
					} else if et, ok := errVal["error_type"].(string); ok && et != "" {
						code = et
					}
					if !retryableSet {
						if r, ok := errVal["retryable"].(bool); ok {
							retryable = r
							retryableSet = true
						}
					}
					if m, ok := errVal["message"].(string); ok && m != "" {
						msg = m
					} else if d, ok := errVal["details"].(string); ok && d != "" {
						msg = d
					}
					if details == nil {
						details = errVal
					}
				}
			}
		} else {
			// Body is not JSON (likely raw HTML from Cloudflare, nginx, etc.)
			cleanBody := strings.TrimSpace(string(body))
			if cleanBody != "" {
				msg = cleanBody
			}
		}
	}

	if !retryableSet && (statusCode == http.StatusTooManyRequests || statusCode == http.StatusServiceUnavailable || statusCode == http.StatusGatewayTimeout) {
		retryable = true
	}

	msg = truncateString(msg, maxErrorMessageLength)

	baseErr := APIError{
		StatusCodeVal: statusCode,
		Code:          code,
		Message:       msg,
		Details:       details,
		Retryable:     retryable,
	}

	// 1. RateLimitError (429)
	if statusCode == http.StatusTooManyRequests || strings.EqualFold(code, "RATE_LIMITED") {
		baseErr.Retryable = true
		if baseErr.Code == "" {
			baseErr.Code = "RATE_LIMITED"
		}
		return &RateLimitError{
			APIError:   baseErr,
			RetryAfter: retryAfter,
		}
	}

	// 2. BlockedError (403, 401, or anti-bot / Cloudflare / CAPTCHA detections)
	upperCode := strings.ToUpper(code)
	upperMsg := strings.ToUpper(msg)
	if statusCode == http.StatusForbidden ||
		statusCode == http.StatusUnauthorized ||
		strings.Contains(upperCode, "BLOCKED") ||
		strings.Contains(upperCode, "BOT_DETECTED") ||
		strings.Contains(upperCode, "CAPTCHA") ||
		strings.Contains(upperMsg, "CLOUDFLARE") ||
		strings.Contains(upperMsg, "JUST A MOMENT") ||
		strings.Contains(upperMsg, "ACCESS DENIED") {
		if baseErr.Code == "" {
			baseErr.Code = "BLOCKED"
		}
		return &BlockedError{
			APIError: baseErr,
		}
	}

	// 3. Generic APIError
	return &baseErr
}

// truncateString safely caps a string to maxLen characters with a suffix.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "... [truncated]"
}
