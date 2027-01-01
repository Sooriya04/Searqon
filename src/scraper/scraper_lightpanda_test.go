package scraper

import (
	"bytes"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"src/utils"
)

func TestLightpandaScraper_RenderDynamicJS(t *testing.T) {
	enabled, lpPath := utils.LoadLightpandaConfig()
	if !enabled || lpPath == "" {
		t.Skip("Lightpanda binary not detected in default paths or disabled; skipping live Lightpanda execution test")
	}

	// Dynamic test server serving HTML with client-side JavaScript execution
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<!DOCTYPE html>
<html>
<head>
    <title>Lightpanda Headless Test</title>
</head>
<body>
    <header>
        <h1>Searqon Intelligence</h1>
    </header>
    <main>
        <div id="static-content">Initial SSR payload.</div>
        <div id="dynamic-target">Loading...</div>
    </main>
    <script>
        document.getElementById('dynamic-target').innerHTML = '<article><p>Dynamically evaluated with Lightpanda JavaScript Engine!</p></article>';
    </script>
</body>
</html>`))
	}))
	defer ts.Close()

	startTime := time.Now()
	result, rawHTML, err := ScrapeWithLightpanda(ts.URL, "SearqonBot/1.0", lpPath, "markdown", startTime, "")
	if err != nil {
		t.Fatalf("ScrapeWithLightpanda failed: %v", err)
	}

	// Verify status & extraction metadata
	if result.StatusCode != 200 {
		t.Errorf("Expected StatusCode 200, got %d", result.StatusCode)
	}
	if result.ExtractionMethod != "lightpanda" {
		t.Errorf("Expected ExtractionMethod 'lightpanda', got %s", result.ExtractionMethod)
	}
	if result.RenderMethod != "lightpanda" {
		t.Errorf("Expected RenderMethod 'lightpanda', got %s", result.RenderMethod)
	}

	// Verify JS execution rendered dynamic DOM nodes
	if !strings.Contains(result.Content, "Dynamically evaluated with Lightpanda JavaScript Engine!") {
		t.Errorf("Expected extracted content to contain JS-rendered text, got:\n%s", result.Content)
	}

	if !strings.Contains(rawHTML, "Dynamically evaluated with Lightpanda JavaScript Engine!") {
		t.Errorf("Expected raw HTML to contain JS-rendered DOM elements")
	}

	if result.Duration <= 0 {
		t.Errorf("Expected positive execution duration, got %dms", result.Duration)
	}
}

func TestLightpandaScraper_InvalidBinaryPath(t *testing.T) {
	startTime := time.Now()
	_, _, err := ScrapeWithLightpanda("https://example.com", "", "/non/existent/path/to/lightpanda", "markdown", startTime, "")
	if err == nil {
		t.Fatalf("Expected error when using invalid lightpanda binary path, got nil")
	}
}

func TestLightpandaScraper_CDP_InvalidEndpoint(t *testing.T) {
	startTime := time.Now()
	_, _, err := ScrapeWithLightpandaCDP("ws://127.0.0.1:59999", "https://example.com", "markdown", startTime, "")
	if err == nil {
		t.Fatalf("Expected error when connecting to unavailable CDP endpoint, got nil")
	}
}

func TestLightpandaScraper_CDP_RenderDynamicJS(t *testing.T) {
	enabled, lpPath := utils.LoadLightpandaConfig()
	if !enabled || lpPath == "" {
		t.Skip("Lightpanda binary not detected; skipping live CDP server test")
	}

	// Spin up local Lightpanda CDP server on test port 9231
	cmd := exec.Command(lpPath, "serve", "--host", "127.0.0.1", "--port", "9231")
	if err := cmd.Start(); err != nil {
		t.Skipf("Failed to start lightpanda serve subprocess: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	// Wait for CDP server to open port
	serverReady := false
	for i := 0; i < 20; i++ {
		time.Sleep(100 * time.Millisecond)
		conn, err := net.DialTimeout("tcp", "127.0.0.1:9231", 100*time.Millisecond)
		if err == nil {
			conn.Close()
			serverReady = true
			break
		}
	}
	if !serverReady {
		t.Fatalf("Lightpanda CDP server failed to listen on 127.0.0.1:9231")
	}

	// Dynamic test server serving client-side JS DOM
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<!DOCTYPE html>
<html>
<head><title>CDP Dynamic Test</title></head>
<body>
    <div id="target">Waiting for client JS...</div>
    <script>
        document.getElementById('target').innerHTML = '<h2>Rendered via Lightpanda CDP WebSocket!</h2>';
    </script>
</body>
</html>`))
	}))
	defer ts.Close()

	startTime := time.Now()
	result, rawHTML, err := ScrapeWithLightpandaCDP("ws://127.0.0.1:9231", ts.URL, "markdown", startTime, "")
	if err != nil {
		t.Fatalf("ScrapeWithLightpandaCDP failed: %v", err)
	}

	if result.StatusCode != 200 {
		t.Errorf("Expected StatusCode 200, got %d", result.StatusCode)
	}
	if result.ExtractionMethod != "lightpanda_cdp" {
		t.Errorf("Expected ExtractionMethod 'lightpanda_cdp', got %s", result.ExtractionMethod)
	}
	if !strings.Contains(result.Content, "Rendered via Lightpanda CDP WebSocket!") {
		t.Errorf("Expected extracted markdown to contain JS-rendered text, got:\n%s", result.Content)
	}
	if !strings.Contains(rawHTML, "Rendered via Lightpanda CDP WebSocket!") {
		t.Errorf("Expected raw HTML to contain dynamic DOM elements")
	}
}

func TestReadCDPFrame_RejectsOversizedOrNegativeLength(t *testing.T) {
	for _, u64Len := range []uint64{
		maxCDPFrameBytes + 1,
		0x7fffffffffffffff,
		0xffffffffffffffff,
	} {
		var buf bytes.Buffer
		buf.Write([]byte{0x81, 127})
		ext := make([]byte, 8)
		binary.BigEndian.PutUint64(ext, u64Len)
		buf.Write(ext)

		if _, err := readCDPFrame(&buf); err == nil {
			t.Errorf("expected error for frame length %d, got nil", u64Len)
		}
	}
}

func TestScrapeWithLightpandaCDP_RejectsNon101Handshake(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n"))
	}()

	_, _, err = ScrapeWithLightpandaCDP("ws://"+ln.Addr().String(), "https://example.com", "markdown", time.Now(), "")
	if err == nil || !strings.Contains(err.Error(), "websocket handshake rejected") {
		t.Fatalf("expected websocket handshake rejected error, got %v", err)
	}
}

func TestBrowserCLI_RejectsLeadingDashArgs(t *testing.T) {
	if _, _, err := ScrapeWithLightpandaProxy("--help", "", "", "/nonexistent", "markdown", time.Now(), ""); err == nil || !strings.Contains(err.Error(), "leading '-'") {
		t.Errorf("expected leading '-' rejection for Lightpanda targetURL, got %v", err)
	}
	if _, _, err := ScrapeWithLightpandaProxy("https://example.com", "--eval=bad", "", "/nonexistent", "markdown", time.Now(), ""); err == nil || !strings.Contains(err.Error(), "leading '-'") {
		t.Errorf("expected leading '-' rejection for Lightpanda userAgent, got %v", err)
	}
	if _, _, err := ScrapeWithCamoufox("-evil", "", "markdown", time.Now(), ""); err == nil || !strings.Contains(err.Error(), "leading '-'") {
		t.Errorf("expected leading '-' rejection for Camoufox targetURL, got %v", err)
	}
	if _, _, err := ScrapeWithCamoufox("https://example.com", "--proxy-bad", "markdown", time.Now(), ""); err == nil || !strings.Contains(err.Error(), "leading '-'") {
		t.Errorf("expected leading '-' rejection for Camoufox proxyURL, got %v", err)
	}
}

func TestReadCDPFrame_ReassemblesFragmentsAndHandlesControlFrames(t *testing.T) {
	var buf bytes.Buffer
	// Fragment 1: FIN=0, opcode=1 (text), "hello "
	buf.Write([]byte{0x01, 6})
	buf.WriteString("hello ")
	// Interleaved Ping: FIN=1, opcode=9
	buf.Write([]byte{0x89, 2})
	buf.WriteString("hi")
	// Fragment 2: FIN=1, opcode=0 (continuation), "world"
	buf.Write([]byte{0x80, 5})
	buf.WriteString("world")

	got, err := readCDPFrame(&buf)
	if err != nil {
		t.Fatalf("readCDPFrame failed: %v", err)
	}
	if string(got) != "hello world" {
		t.Fatalf("expected 'hello world', got %q", string(got))
	}

	// Close frame returns io.EOF
	var closeBuf bytes.Buffer
	closeBuf.Write([]byte{0x88, 0})
	if _, err := readCDPFrame(&closeBuf); err == nil {
		t.Fatalf("expected EOF on close frame, got nil")
	}

	// CDP JSON-RPC error detection
	if err := cdpResponseError(map[string]interface{}{"id": 1, "error": map[string]interface{}{"message": "boom"}}); err == nil {
		t.Fatalf("expected non-nil error for CDP error payload")
	}
}
