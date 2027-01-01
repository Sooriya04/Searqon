package utils

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"src/models"
	"testing"
)

func TestCountWords(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"", 0},
		{"hello", 1},
		{"hello world", 2},
		{"  hello   world  with   spaces ", 4},
	}

	for _, tc := range tests {
		actual := CountWords(tc.input)
		if actual != tc.expected {
			t.Errorf("CountWords(%q) = %d; expected %d", tc.input, actual, tc.expected)
		}
	}
}

func TestCleanText(t *testing.T) {
	input := "┌─── Title ───┐\n# Hello World  \n  This is   a test. \n\n  Another line."
	expected := "Title Hello World This is a test. Another line."
	actual := CleanText(input)
	if actual != expected {
		t.Errorf("CleanText() =\n%q\nexpected:\n%q", actual, expected)
	}
}

func TestTruncateTextByWords(t *testing.T) {
	input := "one two three four five six"
	tests := []struct {
		maxWords int
		expected string
	}{
		{0, "one two three four five six"},
		{-5, "one two three four five six"},
		{3, "one two three ... [Content truncated]"},
		{10, "one two three four five six"},
	}

	for _, tc := range tests {
		actual := TruncateTextByWords(input, tc.maxWords)
		if actual != tc.expected {
			t.Errorf("TruncateTextByWords(%d) = %q; expected %q", tc.maxWords, actual, tc.expected)
		}
	}
}

func TestWriteSearqonError_PreservesRetryable(t *testing.T) {
	rr := httptest.NewRecorder()
	WriteSearqonError(rr, &models.SearqonError{
		StatusCode: http.StatusBadGateway,
		ErrorType:  models.ErrorCode("UPSTREAM_ERR"),
		Message:    "upstream failed",
		Retryable:  true,
	})

	var payload APIResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if payload.Error == nil || !payload.Error.Retryable {
		t.Fatalf("expected Error.Retryable=true, got %+v", payload.Error)
	}
}

func TestRecordEndpointCall_NormalizesAndCapsKeys(t *testing.T) {
	stats.mu.Lock()
	stats.EndpointCalls = make(map[string]uint64)
	stats.mu.Unlock()

	RecordEndpointCall("/r/https://example.com/a")
	RecordEndpointCall("/r/https://example.com/b")
	for i := 0; i < maxEndpointStatsKeys+50; i++ {
		RecordEndpointCall("/404-" + string(rune('a'+i%26)) + "/" + string(rune('0'+i/26)))
	}

	stats.mu.RLock()
	defer stats.mu.RUnlock()
	if stats.EndpointCalls["/r/"] != 2 {
		t.Fatalf("expected /r/ count=2, got %d", stats.EndpointCalls["/r/"])
	}
	if len(stats.EndpointCalls) > maxEndpointStatsKeys+1 {
		t.Fatalf("expected EndpointCalls bounded by %d (+other), got %d", maxEndpointStatsKeys, len(stats.EndpointCalls))
	}
	if stats.EndpointCalls["other"] == 0 {
		t.Fatalf("expected overflow endpoints to bucket under 'other'")
	}
}
