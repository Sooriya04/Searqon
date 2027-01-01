package scraper

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestValidateScrapeURL_SSRF(t *testing.T) {
	// Ensure test override is disabled during unit test to verify real SSRF filter
	disableTestSSRFBypass = true
	defer func() { disableTestSSRFBypass = false }()

	blockedURLs := []string{
		"http://127.0.0.1:8080",
		"http://127.0.0.1/admin",
		"http://localhost/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/internal",
		"http://172.16.0.5:5432",
		"http://192.168.1.1/router",
		"http://[64:ff9b::169.254.169.254]/latest/meta-data/",
		"http://224.0.0.1/",
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379",
	}

	for _, u := range blockedURLs {
		_, err := ValidateScrapeURL(u)
		if err == nil {
			t.Errorf("expected SSRF block for %s, got nil err", u)
		}
	}

	allowedURLs := []string{
		"https://example.com/article",
		"https://en.wikipedia.org/wiki/Go_(programming_language)",
	}

	for _, u := range allowedURLs {
		_, err := ValidateScrapeURL(u)
		if err != nil {
			t.Errorf("expected %s to be allowed, got err: %v", u, err)
		}
	}
}

func TestCheckRedirect_SSRF(t *testing.T) {
	disableTestSSRFBypass = true
	defer func() { disableTestSSRFBypass = false }()

	// Test httpClient.CheckRedirect rejects redirects to private IPs
	redirectReq, err := http.NewRequest("GET", "http://127.0.0.1:8080/admin", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}

	err = httpClient.CheckRedirect(redirectReq, []*http.Request{})
	if err == nil {
		t.Errorf("expected httpClient.CheckRedirect to block private IP, got nil err")
	}

	// Test robotsHttpClient.CheckRedirect rejects redirects to metadata IPs
	metaReq, err := http.NewRequest("GET", "http://169.254.169.254/latest/meta-data/", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}

	err = robotsHttpClient.CheckRedirect(metaReq, []*http.Request{})
	if err == nil {
		t.Errorf("expected robotsHttpClient.CheckRedirect to block metadata IP, got nil err")
	}
}

func TestHTTPClientTransports_HaveSafeDialContext(t *testing.T) {
	SetDisableTestSSRFBypass(true)
	defer SetDisableTestSSRFBypass(false)

	transports := map[string]*http.Transport{
		"httpClient.Transport":  httpClient.Transport.(*http.Transport),
		"SharedDirectTransport": SharedDirectTransport(),
		"robotsHttpClient":      robotsHttpClient.Transport.(*http.Transport),
	}
	for name, tr := range transports {
		if tr == nil || tr.DialContext == nil {
			t.Fatalf("%s missing DialContext (DNS-rebinding SSRF guard)", name)
		}
		if _, err := tr.DialContext(context.Background(), "tcp", "127.0.0.1:80"); err == nil {
			t.Errorf("%s DialContext allowed loopback 127.0.0.1:80", name)
		}
	}

	proxyURL, _ := url.Parse("http://proxy.example.com:8080")
	proxied := newBrowserTransport(http.ProxyURL(proxyURL))
	if proxied.DialContext != nil {
		t.Errorf("expected proxied browser transport to leave DialContext nil")
	}
}

func TestHeadlessBrowsers_BlockSSRF(t *testing.T) {
	SetDisableTestSSRFBypass(true)
	defer SetDisableTestSSRFBypass(false)
	now := time.Now()
	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1:8080/admin",
	} {
		if _, _, err := ScrapeWithLightpandaProxy(target, "", "", "/nonexistent", "markdown", now, ""); err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Errorf("ScrapeWithLightpandaProxy(%s) expected blocked error, got %v", target, err)
		}
		if _, _, err := ScrapeWithLightpandaCDP("127.0.0.1:9222", target, "markdown", now, ""); err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Errorf("ScrapeWithLightpandaCDP(%s) expected blocked error, got %v", target, err)
		}
		if _, _, err := ScrapeWithCamoufox(target, "", "markdown", now, ""); err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Errorf("ScrapeWithCamoufox(%s) expected blocked error, got %v", target, err)
		}
	}
}

func TestIsSSRFError_PreventsEscalation(t *testing.T) {
	ssrfCases := []string{
		`Get "http://169.254.169.254/latest": redirect blocked by SSRF protection: access to private/internal IP (169.254.169.254) blocked`,
		`access to internal hostname 'localhost' is blocked`,
		`unsupported protocol scheme: file`,
	}
	for _, msg := range ssrfCases {
		if !isSSRFError(fmt.Errorf("%s", msg)) {
			t.Errorf("expected isSSRFError(%q) = true", msg)
		}
	}
	if isSSRFError(fmt.Errorf("dial tcp: i/o timeout")) {
		t.Errorf("expected normal timeout error not to be classified as SSRF")
	}
}

func TestIsPrivateOrRestrictedIP_IPv4CompatibleAndLocalNAT64(t *testing.T) {
	SetDisableTestSSRFBypass(true)
	defer SetDisableTestSSRFBypass(false)

	blocked := []string{
		"http://[::127.0.0.1]/",
		"http://[::169.254.169.254]/latest/meta-data/",
		"http://[64:ff9b:1::169.254.169.254]/",
	}
	for _, raw := range blocked {
		if _, err := ValidateScrapeURL(raw); err == nil {
			t.Errorf("expected ValidateScrapeURL(%s) to block IPv4-compatible/NAT64 IP", raw)
		}
	}
}
