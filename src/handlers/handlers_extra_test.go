package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"src/db"
	"src/models"
)

func TestJinaReaderHandler(t *testing.T) {
	// Method guard
	rrMethod := httptest.NewRecorder()
	JinaReaderHandler(rrMethod, httptest.NewRequest(http.MethodPost, "/r/", nil))
	if rrMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rrMethod.Code)
	}

	// Missing URL
	rrMissing := httptest.NewRecorder()
	JinaReaderHandler(rrMissing, httptest.NewRequest(http.MethodGet, "/r/", nil))
	if rrMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rrMissing.Code)
	}

	// Happy path against local test server
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>Jina Test</title></head><body><article><h1>Jina</h1><p>`+strings.Repeat("content ", 30)+`</p></article></body></html>`)
	}))
	defer ts.Close()

	rrOK := httptest.NewRecorder()
	JinaReaderHandler(rrOK, httptest.NewRequest(http.MethodGet, "/r/"+ts.URL+"?bypass_cache=true", nil))
	if rrOK.Code != http.StatusOK || !strings.Contains(rrOK.Body.String(), "content") {
		t.Fatalf("expected 200 with extracted content, got %d: %s", rrOK.Code, rrOK.Body.String())
	}
}

func TestChunkedScrapeHandler(t *testing.T) {
	rrMethod := httptest.NewRecorder()
	ChunkedScrapeHandler(rrMethod, httptest.NewRequest(http.MethodGet, "/scrape/chunked", nil))
	if rrMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rrMethod.Code)
	}

	rrMissing := httptest.NewRecorder()
	ChunkedScrapeHandler(rrMissing, httptest.NewRequest(http.MethodPost, "/scrape/chunked", bytes.NewBufferString(`{}`)))
	if rrMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rrMissing.Code)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><body><article><h1>Chunked</h1><p>`+strings.Repeat("alpha ", 80)+`</p></article></body></html>`)
	}))
	defer ts.Close()

	rrOK := httptest.NewRecorder()
	body := fmt.Sprintf(`{"url":%q,"bypass_cache":true}`, ts.URL)
	ChunkedScrapeHandler(rrOK, httptest.NewRequest(http.MethodPost, "/scrape/chunked", bytes.NewBufferString(body)))
	if rrOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rrOK.Code, rrOK.Body.String())
	}
}

func TestHTMLScrapeHandler(t *testing.T) {
	rrMethod := httptest.NewRecorder()
	HTMLScrapeHandler(rrMethod, httptest.NewRequest(http.MethodGet, "/scrape/html", nil))
	if rrMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rrMethod.Code)
	}

	rrMissing := httptest.NewRecorder()
	HTMLScrapeHandler(rrMissing, httptest.NewRequest(http.MethodPost, "/scrape/html", bytes.NewBufferString(`{"url":"https://example.com"}`)))
	if rrMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rrMissing.Code)
	}

	rrOK := httptest.NewRecorder()
	HTMLScrapeHandler(rrOK, httptest.NewRequest(http.MethodPost, "/scrape/html", bytes.NewBufferString(`{"html":"<html><body><article><h1>Hi</h1><p>Raw HTML extraction test body.</p></article></body></html>","format":"markdown"}`)))
	if rrOK.Code != http.StatusOK || !strings.Contains(rrOK.Body.String(), "Raw HTML extraction") {
		t.Fatalf("expected 200 with extracted text, got %d: %s", rrOK.Code, rrOK.Body.String())
	}
}

func TestFeedHandler(t *testing.T) {
	rrMethod := httptest.NewRecorder()
	FeedHandler(rrMethod, httptest.NewRequest(http.MethodPost, "/feed", nil))
	if rrMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rrMethod.Code)
	}

	rrMissing := httptest.NewRecorder()
	FeedHandler(rrMissing, httptest.NewRequest(http.MethodGet, "/feed", nil))
	if rrMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rrMissing.Code)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>Feed Site</title></head><body><a href="/post-1">Post One</a><p>`+strings.Repeat("news ", 25)+`</p></body></html>`)
	}))
	defer ts.Close()

	rrOK := httptest.NewRecorder()
	FeedHandler(rrOK, httptest.NewRequest(http.MethodGet, "/feed?url="+ts.URL, nil))
	if rrOK.Code != http.StatusOK || !strings.Contains(rrOK.Body.String(), "<rss") {
		t.Fatalf("expected 200 RSS XML, got %d: %s", rrOK.Code, rrOK.Body.String())
	}
}

func TestLogsAndStatsAndDocsHandlers(t *testing.T) {
	// LogsHandler
	rrLogsMethod := httptest.NewRecorder()
	LogsHandler(rrLogsMethod, httptest.NewRequest(http.MethodPost, "/logs", nil))
	if rrLogsMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST /logs, got %d", rrLogsMethod.Code)
	}

	// StatsHandler
	rrStatsMethod := httptest.NewRecorder()
	StatsHandler(rrStatsMethod, httptest.NewRequest(http.MethodPost, "/stats", nil))
	if rrStatsMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST /stats, got %d", rrStatsMethod.Code)
	}
	rrStatsOK := httptest.NewRecorder()
	StatsHandler(rrStatsOK, httptest.NewRequest(http.MethodGet, "/stats", nil))
	if rrStatsOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /stats, got %d", rrStatsOK.Code)
	}

	// OpenAPIHandler & SwaggerUIHandler
	rrSpec := httptest.NewRecorder()
	OpenAPIHandler(rrSpec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rrSpec.Code != http.StatusOK || !json.Valid(rrSpec.Body.Bytes()) {
		t.Fatalf("expected 200 valid JSON from OpenAPIHandler, got %d", rrSpec.Code)
	}

	rrUI := httptest.NewRecorder()
	SwaggerUIHandler(rrUI, httptest.NewRequest(http.MethodGet, "/", nil))
	if rrUI.Code != http.StatusOK || !strings.Contains(rrUI.Body.String(), "swagger-ui") {
		t.Fatalf("expected 200 swagger HTML, got %d", rrUI.Code)
	}
}

func TestSummarizeIndexAndExplainHandlers(t *testing.T) {
	// SummarizeHandler validation
	rrSumMethod := httptest.NewRecorder()
	SummarizeHandler(rrSumMethod, httptest.NewRequest(http.MethodGet, "/summarize", nil))
	if rrSumMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /summarize, got %d", rrSumMethod.Code)
	}
	rrSumMissing := httptest.NewRecorder()
	SummarizeHandler(rrSumMissing, httptest.NewRequest(http.MethodPost, "/summarize", bytes.NewBufferString(`{}`)))
	if rrSumMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing URL in /summarize, got %d", rrSumMissing.Code)
	}

	// SearchIndexHandler validation
	rrIdxMethod := httptest.NewRecorder()
	SearchIndexHandler(rrIdxMethod, httptest.NewRequest(http.MethodGet, "/search/index", nil))
	if rrIdxMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /search/index, got %d", rrIdxMethod.Code)
	}
	rrIdxMissing := httptest.NewRecorder()
	SearchIndexHandler(rrIdxMissing, httptest.NewRequest(http.MethodPost, "/search/index", bytes.NewBufferString(`{}`)))
	if rrIdxMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing query in /search/index, got %d", rrIdxMissing.Code)
	}

	// SearchExplainHandler validation + cached query
	rrExpMissing := httptest.NewRecorder()
	SearchExplainHandler(rrExpMissing, httptest.NewRequest(http.MethodGet, "/search/explain", nil))
	if rrExpMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing q in /search/explain, got %d", rrExpMissing.Code)
	}

	db.SaveSearchCache("explain-cached-test", []models.SearchResult{
		{Title: "Explain Hit", URL: "https://example.com/explain", Source: "searxng"},
	}, "searxng")
	rrExpOK := httptest.NewRecorder()
	SearchExplainHandler(rrExpOK, httptest.NewRequest(http.MethodGet, "/search/explain?q=explain-cached-test", nil))
	if rrExpOK.Code != http.StatusOK || !strings.Contains(rrExpOK.Body.String(), "expanded_query") {
		t.Fatalf("expected 200 explain payload, got %d: %s", rrExpOK.Code, rrExpOK.Body.String())
	}
}

func TestAssignSourceChunks_NonNilEmptySlice(t *testing.T) {
	sources := []models.PipelineSource{
		{URL: "https://example.com/a", Title: "A"},
		{URL: "https://example.com/b", Title: "B"},
	}
	urlToChunks := map[string][]models.Chunk{
		"https://example.com/a": {{Index: 0, Text: "hello", BM25Score: 1.5}},
	}

	assignSourceChunks(sources, urlToChunks)

	if sources[1].Chunks == nil {
		t.Fatal("expected non-nil empty Chunks slice for source without chunks")
	}
	if len(sources[1].Chunks) != 0 {
		t.Fatalf("expected 0 chunks, got %d", len(sources[1].Chunks))
	}
}
