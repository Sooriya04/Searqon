package searqon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearch_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("expected path /search, got %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}

		var req SearchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if req.Query != "go agents" {
			t.Errorf("expected query 'go agents', got %q", req.Query)
		}
		if req.Limit != 5 {
			t.Errorf("expected limit 5, got %d", req.Limit)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": SearchResponse{
				Query:    req.Query,
				Total:    1,
				Duration: 42,
				Provider: "searxng",
				Results: []SearchResult{
					{
						Title:    "Building AI Agents in Go",
						URL:      "https://example.com/go-agents",
						Snippet:  "Go is great for autonomous agents...",
						Source:   "searxng",
						Markdown: "# Go Agents\nContent here...",
						Scraped:  true,
						Score:    0.95,
						Headings: []Heading{
							{Level: 1, Text: "Go Agents", Anchor: "go-agents"},
						},
					},
				},
			},
		})
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	resp, err := client.Search(context.Background(), &SearchRequest{
		Query:  "go agents",
		Limit:  5,
		Scrape: BoolPtr(true),
	})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	if resp.Query != "go agents" || resp.Total != 1 || resp.Provider != "searxng" {
		t.Errorf("unexpected SearchResponse: %+v", resp)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(resp.Results))
	}

	res := resp.Results[0]
	if res.Title != "Building AI Agents in Go" || res.URL != "https://example.com/go-agents" {
		t.Errorf("unexpected result: %+v", res)
	}
	if len(res.Headings) != 1 || res.Headings[0].Text != "Go Agents" {
		t.Errorf("unexpected headings: %+v", res.Headings)
	}
	if res.Metadata.OutboundLinks == nil {
		t.Errorf("expected non-nil outbound links slice")
	}
}

func TestSearch_SearXNGURLOverride(t *testing.T) {
	var capturedHeader string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedHeader = r.Header.Get("X-Searxng-URL")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": SearchResponse{
				Query:   "test",
				Results: nil, // Test nil slice handling
			},
		})
	}))
	defer ts.Close()

	// Client has default searxng URL
	client, err := NewClient(
		WithBaseURL(ts.URL),
		WithSearXNGURL("https://default-searx.internal"),
	)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	// 1. Request overrides default URL
	resp, err := client.Search(context.Background(), &SearchRequest{
		Query:      "test",
		SearXNGURL: "https://custom-searx.internal",
	})
	if err != nil {
		t.Fatalf("search with override failed: %v", err)
	}
	if capturedHeader != "https://custom-searx.internal" {
		t.Errorf("expected header https://custom-searx.internal, got %q", capturedHeader)
	}
	if resp.Results == nil {
		t.Errorf("expected non-nil Results slice even if server returned null")
	}

	// 2. Request without override uses client default
	_, err = client.Search(context.Background(), &SearchRequest{Query: "test"})
	if err != nil {
		t.Fatalf("search without override failed: %v", err)
	}
	if capturedHeader != "https://default-searx.internal" {
		t.Errorf("expected default header https://default-searx.internal, got %q", capturedHeader)
	}
}

func TestSearch_Validation(t *testing.T) {
	client, _ := NewClient()

	// Nil request
	_, err := client.Search(context.Background(), nil)
	if err == nil {
		t.Errorf("expected error for nil request")
	}

	// Empty query
	_, err = client.Search(context.Background(), &SearchRequest{Query: "   "})
	if err == nil {
		t.Errorf("expected error for empty query")
	}
}

func TestPipeline_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pipeline" {
			t.Errorf("expected path /pipeline, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": PipelineResponse{
				Query:       "ai agents architecture",
				FetchedAt:   "2026-11-30T15:00:00Z",
				TotalChunks: 2,
				DurationMS:  150,
				Context:     "Combined context here",
				Sources: []PipelineSource{
					{
						URL:          "https://example.com/source1",
						Title:        "Source 1",
						RenderMethod: "fast_http",
						Cached:       false,
						Chunks: []Chunk{
							{
								Index:      0,
								Text:       "Chunk text 1",
								TokenCount: 15,
								WordCount:  10,
								BM25Score:  3.5,
								Metadata: ChunkMetadata{
									SourceURL:   "https://example.com/source1",
									SourceTitle: "Source 1",
									ChunkIndex:  0,
								},
							},
						},
					},
				},
			},
		})
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	resp, err := client.Pipeline(context.Background(), &PipelineRequest{
		Query:      "ai agents architecture",
		MaxSources: 3,
	})
	if err != nil {
		t.Fatalf("Pipeline failed: %v", err)
	}

	if resp.Query != "ai agents architecture" || resp.TotalChunks != 2 || resp.DurationMS != 150 {
		t.Errorf("unexpected PipelineResponse: %+v", resp)
	}
	if len(resp.Sources) != 1 {
		t.Fatalf("expected 1 source, got %d", len(resp.Sources))
	}
	if len(resp.Sources[0].Chunks) != 1 || resp.Sources[0].Chunks[0].BM25Score != 3.5 {
		t.Errorf("unexpected chunks: %+v", resp.Sources[0].Chunks)
	}
}

func TestPipeline_Validation(t *testing.T) {
	client, _ := NewClient()

	_, err := client.Pipeline(context.Background(), nil)
	if err == nil {
		t.Errorf("expected error for nil pipeline request")
	}

	_, err = client.Pipeline(context.Background(), &PipelineRequest{Query: ""})
	if err == nil {
		t.Errorf("expected error for empty pipeline query")
	}
}

func TestHealth_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Errorf("expected path /health, got %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": HealthResponse{
				Status:    "ok",
				Engine:    "src",
				Endpoints: []string{"/search", "/scrape", "/pipeline", "/health"},
			},
		})
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	resp, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("Health check failed: %v", err)
	}

	if resp.Status != "ok" || resp.Engine != "src" {
		t.Errorf("unexpected HealthResponse: %+v", resp)
	}
	if len(resp.Endpoints) != 4 {
		t.Errorf("expected 4 endpoints, got %d", len(resp.Endpoints))
	}
}

func TestSearch_HTTP200StringError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":false,"error":"rate limited"}`))
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	_, err = client.Search(context.Background(), &SearchRequest{Query: "test"})
	if err == nil {
		t.Fatal("expected error for HTTP 200 success:false string error, got nil")
	}
	if !IsAPIError(err) {
		t.Errorf("expected APIError, got %T: %v", err, err)
	}
}
