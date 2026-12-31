package searqon

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRenderPDF_ByteStream(t *testing.T) {
	mockPDFBytes := []byte("%PDF-1.4 mock binary pdf stream for testing")

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pdf" {
			t.Errorf("expected path /pdf, got %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}

		var req PDFRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("failed to decode PDF request: %v", err)
		}
		if req.URL != "https://example.com/doc" {
			t.Errorf("expected URL https://example.com/doc, got %s", req.URL)
		}
		if req.Format != "pdf" {
			t.Errorf("expected default format pdf, got %s", req.Format)
		}

		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", "attachment; filename=\"searqon-doc.pdf\"")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(mockPDFBytes)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	data, err := client.RenderPDF(context.Background(), &PDFRequest{
		URL: "https://example.com/doc",
	})
	if err != nil {
		t.Fatalf("RenderPDF failed: %v", err)
	}

	if !bytes.Equal(data, mockPDFBytes) {
		t.Errorf("expected %q, got %q", mockPDFBytes, data)
	}
}

func TestRenderPDF_WriterStream(t *testing.T) {
	mockPDFBytes := []byte("%PDF-1.4 stream to writer test")

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(mockPDFBytes)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	var buf bytes.Buffer
	err = client.RenderPDFToWriter(context.Background(), &PDFRequest{
		URL: "https://example.com/writer",
	}, &buf)
	if err != nil {
		t.Fatalf("RenderPDFToWriter failed: %v", err)
	}

	if !bytes.Equal(buf.Bytes(), mockPDFBytes) {
		t.Errorf("expected buffer %q, got %q", mockPDFBytes, buf.Bytes())
	}

	// Test nil writer
	err = client.RenderPDFToWriter(context.Background(), &PDFRequest{URL: "https://example.com"}, nil)
	if err == nil {
		t.Errorf("expected error for nil writer")
	}
}

func TestRenderPDF_ConvenienceAndAlias(t *testing.T) {
	mockPDFBytes := []byte("%PDF-1.4 alias content")

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(mockPDFBytes)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	// Test PDF() helper
	data1, err := client.PDF(context.Background(), "https://example.com")
	if err != nil || !bytes.Equal(data1, mockPDFBytes) {
		t.Fatalf("PDF helper failed: %v", err)
	}

	// Test Screenshot() alias
	data2, err := client.Screenshot(context.Background(), &ScreenshotRequest{URL: "https://example.com"})
	if err != nil || !bytes.Equal(data2, mockPDFBytes) {
		t.Fatalf("Screenshot alias failed: %v", err)
	}
}

func TestRenderPDF_Non200Error(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error": map[string]any{
				"code":    "SCRAPE_FAILED",
				"message": "target page unreachable",
			},
		})
	}))
	defer ts.Close()

	client, _ := NewClient(WithBaseURL(ts.URL))

	_, err := client.RenderPDF(context.Background(), &PDFRequest{
		URL: "https://unreachable.example.com",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !IsAPIError(err) {
		t.Errorf("expected APIError: %v", err)
	}
	var ae *APIError
	if aErr, ok := err.(*APIError); ok {
		ae = aErr
	}
	if ae == nil || ae.StatusCode() != http.StatusBadGateway || ae.ErrorCode() != "SCRAPE_FAILED" {
		t.Errorf("unexpected APIError: %+v", ae)
	}
}

func TestRenderPDF_Validation(t *testing.T) {
	client, _ := NewClient()

	if _, err := client.RenderPDF(context.Background(), nil); err == nil {
		t.Errorf("expected error for nil PDFRequest")
	}

	if _, err := client.RenderPDF(context.Background(), &PDFRequest{URL: ""}); err == nil {
		t.Errorf("expected error for empty PDFRequest URL")
	}
}

func TestRenderPDF_RejectsJSONBody(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":false,"error":"boom"}`))
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	if _, err := client.PDF(context.Background(), "https://example.com"); err == nil {
		t.Fatal("expected error when /pdf returns JSON error body on HTTP 200")
	} else if !IsAPIError(err) {
		t.Errorf("expected APIError, got %T: %v", err, err)
	}
}
