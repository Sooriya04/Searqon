package search

import (
	"context"
	"net/http"
	"testing"

	"src/scraper"
)

func TestSearchSearXNGWithURLRejectsSSRF(t *testing.T) {
	ssrfURLs := []string{
		"http://169.254.169.254/latest/meta-data",
		"http://127.0.0.1:6379",
		"file:///etc/passwd",
	}

	for _, u := range ssrfURLs {
		_, err := searchSearXNGWithURL("test", 5, u)
		if err == nil {
			t.Fatalf("expected SSRF error for customURL %q, got nil", u)
		}
	}
}

func TestFallbackHTTPClient_CheckRedirectSSRFAndLimit(t *testing.T) {
	scraper.SetDisableTestSSRFBypass(true)
	defer scraper.SetDisableTestSSRFBypass(false)

	if fallbackHTTPClient.CheckRedirect == nil {
		t.Fatal("expected fallbackHTTPClient.CheckRedirect to be configured")
	}

	for _, target := range []string{
		"http://127.0.0.1:8080/secret",
		"http://169.254.169.254/latest/meta-data/",
	} {
		req, err := http.NewRequest("GET", target, nil)
		if err != nil {
			t.Fatalf("failed to build request: %v", err)
		}
		if err := fallbackHTTPClient.CheckRedirect(req, nil); err == nil {
			t.Errorf("expected redirect to %s to be blocked by SSRF check", target)
		}
	}

	pubReq, _ := http.NewRequest("GET", "https://example.com/next", nil)
	via := make([]*http.Request, 5)
	if err := fallbackHTTPClient.CheckRedirect(pubReq, via); err == nil {
		t.Errorf("expected CheckRedirect to reject >= 5 redirects")
	}
}

func TestFallbackHTTPClient_HasSafeDialContext(t *testing.T) {
	scraper.SetDisableTestSSRFBypass(true)
	defer scraper.SetDisableTestSSRFBypass(false)

	tr, ok := fallbackHTTPClient.Transport.(*http.Transport)
	if !ok || tr == nil || tr.DialContext == nil {
		t.Fatal("expected fallbackHTTPClient.Transport to configure SafeDialContext")
	}
	if _, err := tr.DialContext(context.Background(), "tcp", "127.0.0.1:8080"); err == nil {
		t.Fatal("expected fallbackHTTPClient DialContext to block 127.0.0.1:8080")
	}
}
