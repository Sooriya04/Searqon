# Searqon Go SDK (`sdk/go`)

The official Go client library for the **[Searqon](https://github.com/Sooriya04/Searqon)** Web Intelligence Engine.

`searqon-go` provides idiomatic, high-performance, and context-aware Go bindings for search aggregation, multi-tier anti-bot scraping, semantic chunking, CSS extraction, domain crawling, and binary PDF rendering.

---

## ⚡ Highlights

- **Pure Standard Library**: Zero external dependencies. Uses only Go standard library (`net/http`, `context`, `encoding/json`, `io`, `time`).
- **Idiomatic Functional Options**: Clean configuration with `WithBaseURL()`, `WithAPIKey()`, `WithSearXNGURL()`, `WithTimeout()`, and `WithHTTPClient()`.
- **Context-First**: Every network and execution method takes `context.Context` as its first parameter for full cancellation and deadline control.
- **Typed Error Hierarchy**: Categorized error types with ergonomic predicates (`IsRateLimit`, `IsBlocked`, `IsConnectionError`, `IsAPIError`).
- **Nil-Safe Guarantees**: Result slices (`Results`, `Headings`, `OutboundLinks`, `Chunks`, `Images`, `Pages`, `Links`) are guaranteed non-nil.
- **Reverse-Proxy Safe**: Sanitizes and truncates HTML error pages (e.g. Cloudflare / nginx 502/403 challenges) to prevent multi-megabyte error strings.

---

## 📦 Installation

```bash
go get github.com/Sooriya04/Searqon/sdk/go
```

*(Requires Go 1.22+)*

---

## 🚀 Quickstart

### 1. Initialize Client

```go
package main

import (
	"log"
	"time"

	"github.com/Sooriya04/Searqon/sdk/go"
)

func main() {
	client, err := searqon.NewClient(
		searqon.WithBaseURL("http://localhost:7493"),
		searqon.WithAPIKey("your-api-key"), // optional
		searqon.WithTimeout(30*time.Second),
	)
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	// Check health
	health, err := client.Health(context.Background())
	if err != nil {
		log.Fatalf("Health check failed: %v", err)
	}
	log.Printf("Searqon status: %s (engine: %s)", health.Status, health.Engine)
}
```

---

### 2. Multi-Source Web Search

Execute ranked search aggregation across upstream engines with optional inline scraping:

```go
resp, err := client.Search(ctx, &searqon.SearchRequest{
	Query:     "autonomous ai agents golang",
	Limit:     5,
	Scrape:    searqon.BoolPtr(true), // inline scrape target pages
	Summarize: true,                 // generate AI summary
})
if err != nil {
	log.Fatalf("Search failed: %v", err)
}

for i, res := range resp.Results {
	fmt.Printf("[%d] %s (Score: %.2f)\n    %s\n", i+1, res.Title, res.Score, res.URL)
	if res.Scraped {
		fmt.Printf("    Markdown: %d chars, %d headings\n", len(res.Markdown), len(res.Headings))
	}
}
```

---

### 3. One-Shot RAG Pipeline (Search -> Scrape -> BM25 Chunking)

Instantly discover, fetch, and chunk relevant passages for LLM context windows:

```go
pipelineResp, err := client.Pipeline(ctx, &searqon.PipelineRequest{
	Query:      "explain transformer multi-head attention",
	MaxSources: 3,
})
if err != nil {
	log.Fatalf("Pipeline failed: %v", err)
}

fmt.Printf("Discovered %d sources with %d total chunks in %dms\n",
	len(pipelineResp.Sources), pipelineResp.TotalChunks, pipelineResp.DurationMS)

for _, src := range pipelineResp.Sources {
	fmt.Printf("Source: %s (%s)\n", src.Title, src.URL)
	for _, chunk := range src.Chunks {
		fmt.Printf("  Chunk %d (BM25: %.2f): %s\n", chunk.Index, chunk.BM25Score, chunk.Text[:80])
	}
}
```

---

### 4. Anti-Bot Web Scraping & Semantic Chunking

Extract single pages with automatic 4-tier anti-bot escalation:

```go
// Single page markdown extraction
scraped, err := client.Scrape(ctx, &searqon.ScrapeRequest{
	URL:    "https://example.com/article",
	Format: "markdown",
})

// Single page with semantic passage chunking
chunked, err := client.ScrapeChunked(ctx, &searqon.ScrapeRequest{
	URL: "https://example.com/research-paper",
})
```

---

### 5. Structured CSS Selector Extraction

Extract precise elements and structured data from any webpage:

```go
data, err := client.Extract(ctx, &searqon.ExtractRequest{
	URL: "https://news.ycombinator.com",
	Selectors: map[string]string{
		"top_story": ".titleline > a",
		"subtext":   ".subtext",
	},
})
if err != nil {
	log.Fatalf("Extraction failed: %v", err)
}

fmt.Printf("Extracted title: %s\n", data.Data["top_story"])
```

---

### 6. Domain Mapping & Recursive Crawling

Discover sitemaps and crawl entire websites recursively:

```go
// Sitemap link discovery
mapRes, err := client.Map(ctx, &searqon.MapRequest{
	URL:   "https://example.com",
	Limit: 50,
})

// Recursive crawl (up to depth 2, max 10 pages)
crawlRes, err := client.Crawl(ctx, &searqon.CrawlRequest{
	URL:   "https://example.com",
	Depth: 2,
	Limit: 10,
})
```

---

### 7. Binary PDF Document Rendering

Render any web page directly into a formatted PDF document:

```go
// Download raw PDF bytes
pdfBytes, err := client.RenderPDF(ctx, &searqon.PDFRequest{
	URL: "https://example.com/whitepaper",
})

// Or stream directly to a file
file, err := os.Create("report.pdf")
if err != nil {
	log.Fatal(err)
}
defer file.Close()

err = client.RenderPDFToWriter(ctx, &searqon.PDFRequest{
	URL: "https://example.com/whitepaper",
}, file)
```

---

## 🛡️ Error Handling

The SDK provides strongly-typed errors and helper predicates to simplify resilience logic:

```go
resp, err := client.Search(ctx, req)
if err != nil {
	switch {
	case searqon.IsRateLimit(err):
		if rle, ok := err.(*searqon.RateLimitError); ok {
			log.Printf("Rate limited (429)! Retry after: %v", rle.RetryAfter)
		}
	case searqon.IsBlocked(err):
		log.Printf("Target page blocked by anti-bot/CAPTCHA: %v", err)
	case searqon.IsConnectionError(err):
		log.Printf("Network timeout or connection drop: %v", err)
	case searqon.IsAPIError(err):
		log.Printf("Server returned API error: %v", err)
	default:
		log.Printf("Unexpected error: %v", err)
	}
}
```

---

## 📁 Examples

Check the [`examples/`](./examples/) directory for complete, runnable programs:
- [`examples/search/main.go`](./examples/search/main.go): Multi-source search and result parsing.
- [`examples/extract/main.go`](./examples/extract/main.go): CSS selector extraction.
- [`examples/pdf/main.go`](./examples/pdf/main.go): Webpage to PDF conversion.

---

## 🧪 Testing

```bash
cd sdk/go
go test -v -race -cover ./...
```

---

## 📄 License

Licensed under the Apache 2.0 License. See [LICENSE](../../LICENSE) for details.
