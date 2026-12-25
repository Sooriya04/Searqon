package scraper

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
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

