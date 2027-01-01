package scraper

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func TestBoundedRawHTMLCache_BasicAndEviction(t *testing.T) {
	// Create cache with capacity 3
	c := newBoundedRawHTMLCache(3)

	c.Store("https://example.com/1", "<html>1</html>")
	c.Store("https://example.com/2", "<html>2</html>")
	c.Store("https://example.com/3", "<html>3</html>")

	if c.Len() != 3 {
		t.Fatalf("expected len 3, got %d", c.Len())
	}

	// Verify all 3 are present
	if val, ok := c.Load("https://example.com/1"); !ok || val != "<html>1</html>" {
		t.Fatalf("expected <html>1</html>, got %q (found: %v)", val, ok)
	}

	// Adding a 4th entry should evict the least recently used
	// Since we just loaded /1, /2 is now the oldest
	c.Store("https://example.com/4", "<html>4</html>")

	if c.Len() != 3 {
		t.Fatalf("expected len 3, got %d", c.Len())
	}

	// /2 should have been evicted
	if _, ok := c.Load("https://example.com/2"); ok {
		t.Fatalf("expected https://example.com/2 to be evicted")
	}

	// /1, /3, /4 should be present
	for _, expectedURL := range []string{"https://example.com/1", "https://example.com/3", "https://example.com/4"} {
		if _, ok := c.Load(expectedURL); !ok {
			t.Fatalf("expected %s to be present", expectedURL)
		}
	}

	// Updating an existing key should update value without increasing len
	c.Store("https://example.com/1", "<html>1-updated</html>")
	if c.Len() != 3 {
		t.Fatalf("expected len 3, got %d", c.Len())
	}
	if val, ok := c.Load("https://example.com/1"); !ok || val != "<html>1-updated</html>" {
		t.Fatalf("expected updated value, got %q", val)
	}
}

func TestBoundedRawHTMLCache_Concurrency(t *testing.T) {
	c := newBoundedRawHTMLCache(16)
	var wg sync.WaitGroup

	for i := 0; i < 50; i++ {
		wg.Add(2)
		urlStr := fmt.Sprintf("https://example.com/%d", i%10)

		go func(u string) {
			defer wg.Done()
			c.Store(u, fmt.Sprintf("<html>%s</html>", u))
		}(urlStr)

		go func(u string) {
			defer wg.Done()
			c.Load(u)
		}(urlStr)
	}

	wg.Wait()
	if c.Len() > 16 {
		t.Fatalf("cache exceeded capacity 16: got %d", c.Len())
	}
}

func TestRobotsCrawlDelay_Clamped(t *testing.T) {
	// Verify that robots crawl-delay is parsed with a 3-second ceiling
	body := "User-agent: *\nCrawl-delay: 120\n"
	parsed := parseRobotsTxt(body)
	if parsed == nil {
		t.Fatal("expected non-nil robots data")
	}
	allowed, delay := isAgentAllowed("https://example.com/test", "*", parsed)
	if !allowed {
		t.Errorf("expected allowed=true")
	}
	if delay > 3*time.Second {
		t.Errorf("expected delay clamped to <= 3s, got %v", delay)
	}
}

func TestScraperClients_DoNotShareCookies(t *testing.T) {
	if httpClient.Jar != nil {
		t.Fatalf("expected httpClient.Jar to be nil, got %T", httpClient.Jar)
	}

	var receivedCookies []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedCookies = append(receivedCookies, r.Header.Get("Cookie"))
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "secret-token", Path: "/"})
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><body>ok</body></html>"))
	}))
	defer ts.Close()

	if _, _, _, _, err := fetchHTTPRaw(ts.URL, GetFastHTTPHeaders(ts.URL), nil, 3*time.Second); err != nil {
		t.Fatalf("first fetchHTTPRaw failed: %v", err)
	}
	if _, _, _, _, err := fetchHTTPRaw(ts.URL, GetFastHTTPHeaders(ts.URL), nil, 3*time.Second); err != nil {
		t.Fatalf("second fetchHTTPRaw failed: %v", err)
	}

	for i, c := range receivedCookies {
		if c != "" {
			t.Errorf("request %d leaked Cookie header %q", i+1, c)
		}
	}
}

func TestResponseReadCaps_RobotsAndPDF(t *testing.T) {
	if maxRobotsTxtBytes != 512<<10 {
		t.Errorf("expected maxRobotsTxtBytes=512KB, got %d", maxRobotsTxtBytes)
	}
	if maxPDFBodyBytes != 20<<20 {
		t.Errorf("expected maxPDFBodyBytes=20MB, got %d", maxPDFBodyBytes)
	}
	// Oversized invalid PDF stream should be capped and fail cleanly without OOM
	oversized := bytes.NewReader(bytes.Repeat([]byte("A"), maxPDFBodyBytes+1024))
	if _, err := ExtractPDFText(oversized); err == nil || !strings.Contains(err.Error(), "PDF") {
		// ExtractPDFBytes returns pdf parse error; just ensure it returns an error cleanly
		if err == nil {
			t.Errorf("expected error for oversized invalid PDF stream")
		}
	}
}

func TestScrapeOptions_MaxTokensAndMaxWordsAppliedConsistently(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<html><body><article><h1>Title</h1><p>")
	for i := 0; i < 300; i++ {
		sb.WriteString("word ")
	}
	sb.WriteString("</p></article></body></html>")
	html := sb.String()

	resTokens := ScrapeHTMLContentWithOptions(html, "https://example.com/a", "https://example.com/a", time.Now(), ScrapeOptions{
		Format:    "markdown",
		MaxTokens: 40,
	})
	if !resTokens.IsTruncated || resTokens.TokenEstimate > 40 {
		t.Errorf("expected MaxTokens=40 truncation, got IsTruncated=%v TokenEstimate=%d", resTokens.IsTruncated, resTokens.TokenEstimate)
	}

	resWords := ScrapeHTMLContentWithOptions(html, "https://example.com/b", "https://example.com/b", time.Now(), ScrapeOptions{
		Format:   "markdown",
		MaxWords: 15,
	})
	if !resWords.IsTruncated || resWords.WordCount > 20 {
		t.Errorf("expected MaxWords=15 truncation, got IsTruncated=%v WordCount=%d", resWords.IsTruncated, resWords.WordCount)
	}
}

func TestConvertTablesInDocument_EscapesHTMLInCells(t *testing.T) {
	raw := `<html><body><table><tr><th>Col</th></tr><tr><td>&lt;script&gt;alert(1)&lt;/script&gt;</td></tr></table></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	ConvertTablesInDocument(doc)
	if doc.Find("script").Length() != 0 {
		t.Fatalf("expected no <script> elements after ConvertTablesInDocument, got %d", doc.Find("script").Length())
	}
	if !strings.Contains(doc.Text(), "| Col |") {
		t.Errorf("expected markdown table in document text, got %q", doc.Text())
	}
}

func TestScrapeCache_DoesNotPersistTruncatedOutput(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<html><body><article><h1>Long Article</h1><p>")
	for i := 0; i < 400; i++ {
		sb.WriteString("information ")
	}
	sb.WriteString("</p></article></body></html>")
	pageHTML := sb.String()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, pageHTML)
	}))
	defer ts.Close()

	target := ts.URL + "/long-post"
	first, _ := ScrapeSingleURLWithOptionsContext(context.Background(), target, ScrapeOptions{
		Format:      "markdown",
		BypassCache: true,
		MaxTokens:   40,
	})
	if !first.Scraped || first.TokenEstimate > 40 {
		t.Fatalf("expected first scrape truncated to <=40 tokens, got Scraped=%v TokenEstimate=%d", first.Scraped, first.TokenEstimate)
	}

	second, _ := ScrapeSingleURLWithOptionsContext(context.Background(), target, ScrapeOptions{
		Format:    "markdown",
		MaxTokens: 300,
	})
	if !second.Cached {
		t.Fatalf("expected second scrape to hit cache")
	}
	if second.TokenEstimate <= 100 {
		t.Fatalf("expected cached scrape to preserve full content for larger MaxTokens=300, got TokenEstimate=%d", second.TokenEstimate)
	}
}

func TestGoqueryFallback_PreservesCodeBlocks(t *testing.T) {
	// Short article (<100 readability chars) forces Strategy 2 goquery fallback
	html := `<html><body><main><p>Example:</p><pre><code>fmt.Println("hi")</code></pre></main></body></html>`
	res := ScrapeHTMLContentWithOptions(html, "https://example.com/docs", "https://example.com/docs", time.Now(), ScrapeOptions{
		Format: "markdown",
	})
	if res.ExtractionMethod != "goquery" {
		t.Fatalf("expected goquery fallback, got %q", res.ExtractionMethod)
	}
	if !strings.Contains(res.Markdown, `fmt.Println("hi")`) {
		t.Fatalf("expected code block preserved in Markdown, got %q", res.Markdown)
	}
}

