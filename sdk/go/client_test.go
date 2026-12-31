package searqon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type dummyData struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func TestNewClient_DefaultsAndOptions(t *testing.T) {
	// 1. Defaults
	c, err := NewClient()
	if err != nil {
		t.Fatalf("unexpected error creating default client: %v", err)
	}
	if c.BaseURL() != DefaultBaseURL {
		t.Errorf("expected base URL %q, got %q", DefaultBaseURL, c.BaseURL())
	}
	if c.UserAgent() != DefaultUserAgent {
		t.Errorf("expected user agent %q, got %q", DefaultUserAgent, c.UserAgent())
	}
	if c.HTTPClient() == nil || c.HTTPClient().Timeout != DefaultTimeout {
		t.Errorf("expected default timeout %v, got %v", DefaultTimeout, c.HTTPClient().Timeout)
	}

	// 2. Options and trailing slash normalization
	customHTTP := &http.Client{Timeout: 5 * time.Second}
	c2, err := NewClient(
		WithBaseURL("https://api.searqon.dev/"),
		WithAPIKey("secret-test-key"),
		WithSearXNGURL("https://searx.example.com///"),
		WithTimeout(15*time.Second),
		WithUserAgent("Custom-Agent/2.0"),
		WithHTTPClient(customHTTP),
	)
	if err != nil {
		t.Fatalf("unexpected error with options: %v", err)
	}

	if c2.BaseURL() != "https://api.searqon.dev" {
		t.Errorf("expected normalized base URL, got %q", c2.BaseURL())
	}
	if c2.SearXNGURL() != "https://searx.example.com" {
		t.Errorf("expected normalized searxng URL, got %q", c2.SearXNGURL())
	}
	if c2.UserAgent() != "Custom-Agent/2.0" {
		t.Errorf("expected custom user agent, got %q", c2.UserAgent())
	}
	if c2.HTTPClient().Timeout != 15*time.Second || customHTTP.Timeout != 5*time.Second {
		t.Errorf("expected copied HTTP client with 15s timeout without mutating customHTTP (5s), got %v / %v", c2.HTTPClient().Timeout, customHTTP.Timeout)
	}
	cCustomOnly, err := NewClient(WithHTTPClient(customHTTP))
	if err != nil || cCustomOnly.HTTPClient() != customHTTP {
		t.Errorf("expected custom HTTP client pointer when WithTimeout is not set")
	}

	// 3. Validation errors
	_, err = NewClient(WithBaseURL("ftp://invalid.scheme"))
	if err == nil {
		t.Errorf("expected error for non-http(s) scheme, got nil")
	}
	_, err = NewClient(WithBaseURL("http://"))
	if err == nil {
		t.Errorf("expected error for empty host in base URL, got nil")
	}
	_, err = NewClient(WithSearXNGURL("invalid-url-no-scheme"))
	if err == nil {
		t.Errorf("expected error for invalid SearXNG URL, got nil")
	}
}

func TestDoRequest_HeadersAndAuth(t *testing.T) {
	var capturedHeaders http.Header
	var capturedMethod string
	var capturedPath string
	var capturedBody dummyData

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedHeaders = r.Header.Clone()
		capturedMethod = r.Method
		capturedPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&capturedBody)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": dummyData{
				ID:   42,
				Name: "answer",
			},
		})
	}))
	defer ts.Close()

	c, err := NewClient(
		WithBaseURL(ts.URL),
		WithAPIKey("bearer-token-123"),
		WithSearXNGURL("https://searx.internal"),
	)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	reqPayload := dummyData{ID: 10, Name: "input"}
	overrideHeaders := map[string]string{
		"X-Custom-Header": "value-xyz",
	}

	resp, err := doRequest[dummyData](ctx, c, http.MethodPost, "/api/v1/test", reqPayload, overrideHeaders)
	if err != nil {
		t.Fatalf("doRequest failed: %v", err)
	}

	if capturedMethod != http.MethodPost {
		t.Errorf("expected POST, got %s", capturedMethod)
	}
	if capturedPath != "/api/v1/test" {
		t.Errorf("expected /api/v1/test, got %s", capturedPath)
	}
	if capturedBody.ID != 10 || capturedBody.Name != "input" {
		t.Errorf("expected request body ID=10, Name=input, got %+v", capturedBody)
	}
	if capturedHeaders.Get("Authorization") != "Bearer bearer-token-123" {
		t.Errorf("expected Authorization header, got %q", capturedHeaders.Get("Authorization"))
	}
	if capturedHeaders.Get("X-Searxng-URL") != "https://searx.internal" {
		t.Errorf("expected X-Searxng-URL header, got %q", capturedHeaders.Get("X-Searxng-URL"))
	}
	if capturedHeaders.Get("X-Custom-Header") != "value-xyz" {
		t.Errorf("expected custom header value-xyz, got %q", capturedHeaders.Get("X-Custom-Header"))
	}
	if capturedHeaders.Get("User-Agent") != DefaultUserAgent {
		t.Errorf("expected User-Agent %q, got %q", DefaultUserAgent, capturedHeaders.Get("User-Agent"))
	}

	if resp.ID != 42 || resp.Name != "answer" {
		t.Errorf("expected unwrapped data ID=42, got %+v", resp)
	}
}

func TestDoRequest_DirectPayloadUnwrapping(t *testing.T) {
	// Server responds directly without envelope: {"id": 99, "name": "direct"}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(dummyData{ID: 99, Name: "direct"})
	}))
	defer ts.Close()

	c, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	resp, err := doRequest[dummyData](context.Background(), c, http.MethodGet, "/direct", nil, nil)
	if err != nil {
		t.Fatalf("expected direct unwrap to succeed, got %v", err)
	}
	if resp.ID != 99 || resp.Name != "direct" {
		t.Errorf("expected ID=99, got %+v", resp)
	}
}

func TestDoRequest_RateLimitError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error": map[string]any{
				"code":    "RATE_LIMITED",
				"message": "Too many requests",
			},
		})
	}))
	defer ts.Close()

	c, _ := NewClient(WithBaseURL(ts.URL))
	_, err := doRequest[dummyData](context.Background(), c, http.MethodGet, "/limited", nil, nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !IsRateLimit(err) {
		t.Errorf("expected IsRateLimit(err) to be true, err: %v", err)
	}

	var rle *RateLimitError
	if !strings.Contains(err.Error(), "429") {
		t.Errorf("expected 429 in error message: %v", err)
	}
	if rleErr, ok := err.(*RateLimitError); ok {
		rle = rleErr
	}
	if rle == nil || rle.RetryAfter != 30*time.Second {
		t.Errorf("expected RetryAfter 30s, got %v", rle)
	}
}

func TestDoRequest_BlockedError(t *testing.T) {
	// Test HTTP 403 with anti-bot message
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error": map[string]any{
				"code":    "BOT_DETECTED",
				"message": "Cloudflare challenge detected",
			},
		})
	}))
	defer ts.Close()

	c, _ := NewClient(WithBaseURL(ts.URL))
	_, err := doRequest[dummyData](context.Background(), c, http.MethodGet, "/scrape", nil, nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !IsBlocked(err) {
		t.Errorf("expected IsBlocked(err) to be true, err: %v", err)
	}
	var be *BlockedError
	if bErr, ok := err.(*BlockedError); ok {
		be = bErr
	}
	if be == nil || be.StatusCode() != http.StatusForbidden {
		t.Errorf("expected BlockedError with 403, got %v", be)
	}
}

func TestDoRequest_HTMLErrorTruncation(t *testing.T) {
	// Generate > 2000 chars of HTML error (e.g. standard Cloudflare 1020 error page)
	longHTML := "<html><head><title>Attention Required! | Cloudflare</title></head><body>" +
		strings.Repeat("<div>Sorry, you have been blocked.</div>", 100) +
		"</body></html>"

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(longHTML))
	}))
	defer ts.Close()

	c, _ := NewClient(WithBaseURL(ts.URL))
	_, err := doRequest[dummyData](context.Background(), c, http.MethodGet, "/html-block", nil, nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !IsBlocked(err) {
		t.Errorf("expected IsBlocked for HTML Cloudflare block, err: %v", err)
	}

	errMsg := err.Error()
	if len(errMsg) > 1100 {
		t.Errorf("error message was not truncated, length is %d", len(errMsg))
	}
	if !strings.Contains(errMsg, "[truncated]") {
		t.Errorf("expected [truncated] marker in error message: %s", errMsg)
	}
}

func TestDoRequest_APIError500(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error": map[string]any{
				"code":    "SEARCH_FAILED",
				"message": "all upstream engines timed out",
			},
		})
	}))
	defer ts.Close()

	c, _ := NewClient(WithBaseURL(ts.URL))
	_, err := doRequest[dummyData](context.Background(), c, http.MethodGet, "/search", nil, nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !IsAPIError(err) {
		t.Errorf("expected IsAPIError to be true: %v", err)
	}
	var ae *APIError
	if aErr, ok := err.(*APIError); ok {
		ae = aErr
	}
	if ae == nil || ae.StatusCode() != http.StatusInternalServerError || ae.ErrorCode() != "SEARCH_FAILED" {
		t.Errorf("expected 500 SEARCH_FAILED APIError, got %+v", ae)
	}
}

func TestDoRequest_ContextCancellation(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	c, _ := NewClient(WithBaseURL(ts.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := doRequest[dummyData](ctx, c, http.MethodGet, "/slow", nil, nil)
	if err == nil {
		t.Fatal("expected context deadline error, got nil")
	}

	if !IsConnectionError(err) {
		t.Errorf("expected IsConnectionError for context cancellation: %v", err)
	}
}

func TestDoRequest_NilClient(t *testing.T) {
	_, err := doRequest[dummyData](context.Background(), nil, http.MethodGet, "/nil", nil, nil)
	if err == nil {
		t.Fatal("expected error for nil client, got nil")
	}
	if !IsConnectionError(err) {
		t.Errorf("expected ConnectionError for nil client: %v", err)
	}
}

func TestDoRequest_EmptyBodySuccess(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	c, _ := NewClient(WithBaseURL(ts.URL))
	resp, err := doRequest[dummyData](context.Background(), c, http.MethodDelete, "/empty", nil, nil)
	if err != nil {
		t.Fatalf("expected success on empty body, got %v", err)
	}
	if resp.ID != 0 || resp.Name != "" {
		t.Errorf("expected zero struct, got %+v", resp)
	}
}

func TestDoRequest_EnvelopeFailure(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error": map[string]any{
				"code":    "BUSINESS_LOGIC_ERROR",
				"message": "failed business rule",
			},
		})
	}))
	defer ts.Close()

	c, _ := NewClient(WithBaseURL(ts.URL))
	_, err := doRequest[dummyData](context.Background(), c, http.MethodGet, "/rule", nil, nil)
	if err == nil {
		t.Fatal("expected error from envelope failure, got nil")
	}
	if !IsAPIError(err) {
		t.Fatalf("expected APIError, got %v", err)
	}
	var ae *APIError
	if strings.Contains(err.Error(), "BUSINESS_LOGIC_ERROR") == false {
		t.Errorf("expected code in error message: %v", err)
	}
	if aErr, ok := err.(*APIError); ok {
		ae = aErr
		if ae.ErrorCode() != "BUSINESS_LOGIC_ERROR" {
			t.Errorf("expected code BUSINESS_LOGIC_ERROR, got %s", ae.ErrorCode())
		}
	}
}

func TestErrorHierarchyAndPredicates(t *testing.T) {
	connErr := &ConnectionError{Message: "dial timeout"}
	if connErr.StatusCode() != 0 || connErr.ErrorCode() != "CONNECTION_ERROR" {
		t.Errorf("unexpected connErr code/status: %+v", connErr)
	}
	if !IsConnectionError(connErr) {
		t.Errorf("expected IsConnectionError true")
	}

	apiErr := &APIError{StatusCodeVal: 502, Code: "BAD_GATEWAY", Message: "gateway down"}
	if apiErr.StatusCode() != 502 || apiErr.ErrorCode() != "BAD_GATEWAY" {
		t.Errorf("unexpected apiErr code/status: %+v", apiErr)
	}
	if !IsAPIError(apiErr) {
		t.Errorf("expected IsAPIError true")
	}

	rateErr := &RateLimitError{
		APIError: APIError{StatusCodeVal: 429, Code: "RATE_LIMITED", Message: "slow down"},
	}
	if !IsRateLimit(rateErr) {
		t.Errorf("expected IsRateLimit true")
	}

	blockErr := &BlockedError{
		APIError: APIError{StatusCodeVal: 403, Code: "BOT_DETECTED", Message: "captcha triggered"},
	}
	if !IsBlocked(blockErr) {
		t.Errorf("expected IsBlocked true")
	}

	// Nil error safety
	if IsRateLimit(nil) || IsBlocked(nil) || IsConnectionError(nil) || IsAPIError(nil) {
		t.Errorf("predicates must return false for nil errors")
	}
}

func TestNewClient_WithTimeoutDoesNotMutateSharedHTTPClient(t *testing.T) {
	shared := &http.Client{Timeout: 30 * time.Second}

	c1, err := NewClient(WithHTTPClient(shared), WithTimeout(2*time.Second))
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	if shared.Timeout != 30*time.Second {
		t.Fatalf("expected shared.Timeout to stay 30s, got %v", shared.Timeout)
	}
	if c1.httpClient.Timeout != 2*time.Second {
		t.Fatalf("expected c1 timeout 2s, got %v", c1.httpClient.Timeout)
	}

	c2, err := NewClient(WithTimeout(5*time.Second), WithHTTPClient(shared))
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	if shared.Timeout != 30*time.Second {
		t.Fatalf("expected shared.Timeout to stay 30s, got %v", shared.Timeout)
	}
	if c2.httpClient.Timeout != 5*time.Second {
		t.Fatalf("expected c2 timeout 5s regardless of option order, got %v", c2.httpClient.Timeout)
	}
}

func TestParseHTTPError_NestedErrorTypeAndRetryable(t *testing.T) {
	err := parseHTTPError(http.StatusBadGateway, []byte(`{"success":false,"error":{"error_type":"UPSTREAM_ERR","message":"bad gateway","retryable":true}}`), http.Header{})
	var ae *APIError
	if aErr, ok := err.(*APIError); ok {
		ae = aErr
	}
	if ae == nil || ae.Code != "UPSTREAM_ERR" || !ae.Retryable {
		t.Fatalf("expected APIError with Code=UPSTREAM_ERR and Retryable=true, got %#v", err)
	}

	err503 := parseHTTPError(http.StatusServiceUnavailable, []byte(`{"error":"unavailable"}`), http.Header{})
	if aErr, ok := err503.(*APIError); !ok || !aErr.Retryable {
		t.Fatalf("expected 503 to default Retryable=true, got %#v", err503)
	}
}

