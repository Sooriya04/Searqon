package searqon

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
)

// RenderPDF renders the target web page into a structured PDF document and returns the raw bytes.
func (c *Client) RenderPDF(ctx context.Context, req *PDFRequest) ([]byte, error) {
	if req == nil {
		return nil, errors.New("pdf request cannot be nil")
	}
	if strings.TrimSpace(req.URL) == "" {
		return nil, errors.New("pdf target URL cannot be empty")
	}

	clone := *req
	if clone.Format == "" {
		clone.Format = "pdf"
	}

	bodyBytes, resp, err := doRequestRaw(ctx, c, http.MethodPost, "/pdf", &clone, nil)
	if err != nil {
		return nil, err
	}

	var ct string
	var hdr http.Header
	if resp != nil {
		hdr = resp.Header
		ct = strings.ToLower(resp.Header.Get("Content-Type"))
	}
	if len(bodyBytes) == 0 || (!strings.Contains(ct, "application/pdf") && !bytes.HasPrefix(bodyBytes, []byte("%PDF-"))) {
		return nil, parseHTTPError(http.StatusOK, bodyBytes, hdr)
	}

	return bodyBytes, nil
}

// RenderPDFToWriter renders the PDF document and streams the bytes directly into an io.Writer.
func (c *Client) RenderPDFToWriter(ctx context.Context, req *PDFRequest, w io.Writer) error {
	if w == nil {
		return errors.New("writer cannot be nil")
	}

	data, err := c.RenderPDF(ctx, req)
	if err != nil {
		return err
	}

	_, err = w.Write(data)
	return err
}

// PDF is a convenience helper that renders a URL to PDF with default options.
func (c *Client) PDF(ctx context.Context, targetURL string) ([]byte, error) {
	return c.RenderPDF(ctx, &PDFRequest{URL: targetURL})
}

// Screenshot is a backward-compatible alias delegating to RenderPDF.
func (c *Client) Screenshot(ctx context.Context, req *PDFRequest) ([]byte, error) {
	return c.RenderPDF(ctx, req)
}
