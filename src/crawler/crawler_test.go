package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"src/models"
)

func TestMapSiteURLs(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<!DOCTYPE html>
<html>
<head><title>Sitemap Test Page</title></head>
<body>
    <nav>
        <a href="/about">About Us</a>
        <a href="/pricing">Pricing Plans</a>
        <a href="/docs/api">API Reference</a>
        <a href="https://external-competitor.com/link">External Link</a>
        <a href="#jump-target">Anchor Link</a>
        <a href="">Empty Link</a>
    </nav>
    <main>
        <h1>Welcome</h1>
    </main>
</body>
</html>`))
	}))
	defer ts.Close()

	// Test mapping internal URLs with a limit
	result := MapSiteURLs(ts.URL, 10)
	if result.Error != "" {
		t.Fatalf("MapSiteURLs returned unexpected error: %s", result.Error)
	}

	if result.SourceURL != ts.URL {
		t.Errorf("Expected SourceURL %s, got %s", ts.URL, result.SourceURL)
	}

	if len(result.Links) < 3 {
		t.Errorf("Expected at least 3 internal links, got %d", len(result.Links))
	}

	for _, link := range result.Links {
		if strings.Contains(link.URL, "external-competitor.com") {
			t.Errorf("External link should have been filtered out: %s", link.URL)
		}
		if strings.Contains(link.URL, "#jump-target") {
			t.Errorf("Fragment should have been stripped: %s", link.URL)
		}
	}

	// Verify limit behavior
	limitedResult := MapSiteURLs(ts.URL, 1)
	if len(limitedResult.Links) > 1 {
		t.Errorf("Expected at most 1 link when limit=1, got %d", len(limitedResult.Links))
	}
}

func TestMapSiteURLs_InvalidURL(t *testing.T) {
	result := MapSiteURLs("http://invalid-non-existent-domain-1234567.xyz", 5)
	if result.Error == "" {
		t.Errorf("Expected error for unreachable domain, got none")
	}
}

func TestCrawlSite(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<html><body><h1>Home</h1><a href="/page1">Page 1</a></body></html>`)
		case "/page1":
			fmt.Fprint(w, `<html><body><h1>Page 1</h1><a href="/page2">Page 2</a></body></html>`)
		case "/page2":
			fmt.Fprint(w, `<html><body><h1>Page 2</h1>Content here</body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	var streamedPages int
	res := CrawlSite(ts.URL, 5, 2, "markdown", func(page models.ScrapeResult) {
		streamedPages++
	})

	if res.Error != "" {
		t.Fatalf("CrawlSite failed: %s", res.Error)
	}

	if res.Total == 0 {
		t.Errorf("Expected at least 1 crawled page, got 0")
	}

	if streamedPages == 0 {
		t.Errorf("Expected callback invocation for streamed pages")
	}

	// Test CrawlSite with Cached Pages (OutboundLinks and Markdown link extraction)
	resCached := CrawlSite(ts.URL, 5, 2, "markdown", nil)
	if resCached.Error != "" {
		t.Fatalf("CrawlSite on cached pages failed: %s", resCached.Error)
	}
	if resCached.Total != 3 {
		t.Errorf("Expected 3 crawled pages from cache, got %d", resCached.Total)
	}
}

func TestCrawlSite_RelativeLinkResolution(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<html><body><h1>Home</h1><a href="/docs/intro">Docs</a></body></html>`)
		case "/docs/intro":
			// Relative link without leading slash should resolve against /docs/intro -> /docs/chapter1
			fmt.Fprint(w, `<html><body><h1>Docs Intro</h1><a href="chapter1">Chapter 1</a></body></html>`)
		case "/docs/chapter1":
			fmt.Fprint(w, `<html><body><h1>Chapter 1</h1>Content here</body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	res := CrawlSite(ts.URL, 5, 2, "markdown", nil)
	if res.Error != "" {
		t.Fatalf("CrawlSite failed: %s", res.Error)
	}

	foundChapter := false
	for _, page := range res.Pages {
		if strings.HasSuffix(page.URL, "/docs/chapter1") {
			foundChapter = true
			break
		}
	}
	if !foundChapter {
		t.Errorf("Expected crawler to resolve relative link 'chapter1' against parent '/docs/intro' to '/docs/chapter1'")
	}
}

func TestCrawlSite_ConcurrentNoPanic(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		path := r.URL.Path
		switch {
		case path == "/":
			fmt.Fprint(w, `<html><body>
				<a href="/p1">P1</a>
				<a href="/p2">P2</a>
				<a href="/p3">P3</a>
				<a href="/p4">P4</a>
				<a href="/p5">P5</a>
			</body></html>`)
		case strings.HasPrefix(path, "/p"):
			num := strings.TrimPrefix(path, "/p")
			fmt.Fprintf(w, `<html><body>
				<h1>Page %s</h1>
				<a href="/sub%s_1">Sub 1</a>
				<a href="/sub%s_2">Sub 2</a>
				<a href="/">Home</a>
			</body></html>`, num, num, num)
		default:
			fmt.Fprintf(w, `<html><body>Leaf node %s</body></html>`, path)
		}
	}))
	defer ts.Close()

	// Run multiple iterations of concurrent crawl to ensure no race or closed channel panic occurs
	for i := 0; i < 5; i++ {
		res := CrawlSite(ts.URL, 20, 2, "markdown", nil)
		if res.Error != "" {
			t.Fatalf("CrawlSite run %d failed: %s", i, res.Error)
		}
		if res.Total < 6 {
			t.Errorf("Expected at least 6 crawled pages in run %d, got %d", i, res.Total)
		}
	}
}

func TestCrawlSiteWithContext_CancelledDoesNotLeakGoroutines(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if r.URL.Path == "/" {
			var links strings.Builder
			for i := 0; i < 30; i++ {
				fmt.Fprintf(&links, `<a href="/page-%d">Page %d</a>`, i, i)
			}
			fmt.Fprintf(w, `<html><body>%s</body></html>`, links.String())
			return
		}
		time.Sleep(150 * time.Millisecond)
		fmt.Fprint(w, `<html><body>Child page</body></html>`)
	}))
	defer ts.Close()

	// Warm up any one-time package goroutines before measuring baseline
	_ = CrawlSiteWithContext(context.Background(), ts.URL, 1, 0, "markdown", nil)
	time.Sleep(50 * time.Millisecond)
	baseline := runtime.NumGoroutine()

	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		_ = CrawlSiteWithContext(ctx, ts.URL, 25, 2, "markdown", nil)
		cancel()
	}

	// Allow any short-lived HTTP transport/idle goroutines to settle
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baseline+2 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Errorf("goroutine leak after cancelled crawls: baseline=%d current=%d", baseline, runtime.NumGoroutine())
}

