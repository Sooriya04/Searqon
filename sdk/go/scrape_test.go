package searqon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestScrape_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/scrape" {
			t.Errorf("expected path /scrape, got %s", r.URL.Path)
		}

		var req ScrapeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("failed to decode scrape request: %v", err)
		}
		if req.URL != "https://example.com/article" {
			t.Errorf("expected URL https://example.com/article, got %s", req.URL)
		}
		if req.Format != "markdown" {
			t.Errorf("expected default format markdown, got %s", req.Format)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": ScrapeResult{
				URL:          req.URL,
				Title:        "Example Article",
				Content:      "Plain content text",
				Markdown:     "# Example Article\nBody content",
				WordCount:    4,
				Domain:       "example.com",
				Scraped:      true,
				RenderMethod: "fast_http",
				Headings: []Heading{
					{Level: 1, Text: "Example Article", Anchor: "example-article"},
				},
				OutboundLinks: []string{"https://example.com/about"},
			},
		})
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	resp, err := client.Scrape(context.Background(), &ScrapeRequest{
		URL: "https://example.com/article",
	})
	if err != nil {
		t.Fatalf("Scrape failed: %v", err)
	}

	if resp.Title != "Example Article" || resp.WordCount != 4 || !resp.Scraped {
		t.Errorf("unexpected scrape result: %+v", resp)
	}
	if len(resp.Headings) != 1 || resp.Headings[0].Text != "Example Article" {
		t.Errorf("unexpected headings: %+v", resp.Headings)
	}
	if len(resp.OutboundLinks) != 1 || resp.OutboundLinks[0] != "https://example.com/about" {
		t.Errorf("unexpected outbound links: %+v", resp.OutboundLinks)
	}
	// Assert guaranteed non-nil slices
	if resp.Images == nil || resp.Chunks == nil {
		t.Errorf("expected Images and Chunks to be non-nil slices")
	}
}

func TestScrapeChunked_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/scrape/chunked" {
			t.Errorf("expected path /scrape/chunked, got %s", r.URL.Path)
		}

		var req ScrapeRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !req.Chunk {
			t.Errorf("expected Chunk=true to be enforced on /scrape/chunked")
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": ScrapeResult{
				URL:     req.URL,
				Title:   "Chunked Page",
				Scraped: true,
				Chunks: []Chunk{
					{
						Index:      0,
						Text:       "Chunk passage one",
						TokenCount: 10,
						WordCount:  3,
						Metadata: ChunkMetadata{
							ChunkIndex: 0,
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

	resp, err := client.ScrapeChunked(context.Background(), &ScrapeRequest{
		URL: "https://example.com/chunked",
	})
	if err != nil {
		t.Fatalf("ScrapeChunked failed: %v", err)
	}

	if len(resp.Chunks) != 1 || resp.Chunks[0].Text != "Chunk passage one" {
		t.Errorf("unexpected chunks: %+v", resp.Chunks)
	}
}

func TestBatchScrape_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/scrape/batch" {
			t.Errorf("expected path /scrape/batch, got %s", r.URL.Path)
		}

		var req BatchScrapeRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.URLs) != 2 {
			t.Errorf("expected 2 URLs, got %d", len(req.URLs))
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": []ScrapeResult{
				{URL: req.URLs[0], Title: "Page 1", Scraped: true},
				{URL: req.URLs[1], Title: "Page 2", Scraped: true},
			},
		})
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	results, err := client.BatchScrape(context.Background(), &BatchScrapeRequest{
		URLs: []string{"https://example.com/1", "https://example.com/2"},
	})
	if err != nil {
		t.Fatalf("BatchScrape failed: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].Title != "Page 1" || results[1].Title != "Page 2" {
		t.Errorf("unexpected results: %+v", results)
	}
	// Assert slice normalization on each result
	for i, r := range results {
		if r.OutboundLinks == nil || r.Images == nil || r.Chunks == nil || r.Headings == nil {
			t.Errorf("result %d has nil slice fields", i)
		}
	}
}

func TestExtract_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/extract" {
			t.Errorf("expected path /extract, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": ExtractResponse{
				Title: "Product Page",
				URL:   "https://example.com/product",
				Data: map[string]string{
					"price": "$99.99",
					"sku":   "SKU-12345",
				},
				TokenEstimate: 120,
			},
		})
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	resp, err := client.Extract(context.Background(), &ExtractRequest{
		URL: "https://example.com/product",
		Selectors: map[string]string{
			"price": ".product-price",
			"sku":   "#sku",
		},
	})
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}

	if resp.Title != "Product Page" || resp.Data["price"] != "$99.99" || resp.Data["sku"] != "SKU-12345" {
		t.Errorf("unexpected ExtractResponse: %+v", resp)
	}
	if resp.Headings == nil {
		t.Errorf("expected non-nil Headings slice")
	}
}

func TestMap_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/map" {
			t.Errorf("expected path /map, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": MapResult{
				SourceURL: "https://example.com",
				Count:     2,
				Duration:  80,
				Links: []MapLink{
					{URL: "https://example.com/docs", Title: "Documentation"},
					{URL: "https://example.com/pricing", Title: "Pricing"},
				},
			},
		})
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	resp, err := client.Map(context.Background(), &MapRequest{
		URL:   "https://example.com",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("Map failed: %v", err)
	}

	if resp.SourceURL != "https://example.com" || resp.Count != 2 || len(resp.Links) != 2 {
		t.Errorf("unexpected MapResult: %+v", resp)
	}
	if resp.Links[0].Title != "Documentation" {
		t.Errorf("unexpected link title: %s", resp.Links[0].Title)
	}
}

func TestCrawl_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/crawl" {
			t.Errorf("expected path /crawl, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": CrawlResult{
				SourceURL: "https://example.com",
				Total:     1,
				Duration:  150,
				Pages: []ScrapeResult{
					{
						URL:     "https://example.com",
						Title:   "Home",
						Scraped: true,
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

	resp, err := client.Crawl(context.Background(), &CrawlRequest{
		URL:   "https://example.com",
		Limit: 5,
		Depth: 1,
	})
	if err != nil {
		t.Fatalf("Crawl failed: %v", err)
	}

	if resp.Total != 1 || len(resp.Pages) != 1 || resp.Pages[0].Title != "Home" {
		t.Errorf("unexpected CrawlResult: %+v", resp)
	}
	if resp.Pages[0].OutboundLinks == nil {
		t.Errorf("expected non-nil OutboundLinks on crawled page")
	}
}

func TestScrape_Validations(t *testing.T) {
	client, _ := NewClient()

	// Scrape
	if _, err := client.Scrape(context.Background(), nil); err == nil {
		t.Errorf("expected error for nil ScrapeRequest")
	}
	if _, err := client.Scrape(context.Background(), &ScrapeRequest{URL: ""}); err == nil {
		t.Errorf("expected error for empty ScrapeRequest URL")
	}

	// ScrapeChunked
	if _, err := client.ScrapeChunked(context.Background(), nil); err == nil {
		t.Errorf("expected error for nil ScrapeChunked request")
	}
	if _, err := client.ScrapeChunked(context.Background(), &ScrapeRequest{URL: "  "}); err == nil {
		t.Errorf("expected error for empty ScrapeChunked URL")
	}

	// BatchScrape
	if _, err := client.BatchScrape(context.Background(), nil); err == nil {
		t.Errorf("expected error for nil BatchScrapeRequest")
	}
	if _, err := client.BatchScrape(context.Background(), &BatchScrapeRequest{URLs: nil}); err == nil {
		t.Errorf("expected error for empty BatchScrape URLs")
	}

	// Extract
	if _, err := client.Extract(context.Background(), nil); err == nil {
		t.Errorf("expected error for nil ExtractRequest")
	}
	if _, err := client.Extract(context.Background(), &ExtractRequest{URL: ""}); err == nil {
		t.Errorf("expected error for empty Extract URL")
	}

	// Map
	if _, err := client.Map(context.Background(), nil); err == nil {
		t.Errorf("expected error for nil MapRequest")
	}
	if _, err := client.Map(context.Background(), &MapRequest{URL: ""}); err == nil {
		t.Errorf("expected error for empty Map URL")
	}

	// Crawl
	if _, err := client.Crawl(context.Background(), nil); err == nil {
		t.Errorf("expected error for nil CrawlRequest")
	}
	if _, err := client.Crawl(context.Background(), &CrawlRequest{URL: ""}); err == nil {
		t.Errorf("expected error for empty Crawl URL")
	}
}

func TestBatchScrape_NullData(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"data":null}`))
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	results, err := client.BatchScrape(context.Background(), &BatchScrapeRequest{
		URLs: []string{"https://example.com"},
	})
	if err != nil {
		t.Fatalf("expected nil error on {\"success\":true,\"data\":null}, got %v", err)
	}
	if results == nil || len(results) != 0 {
		t.Errorf("expected empty non-nil slice, got %#v", results)
	}
}
