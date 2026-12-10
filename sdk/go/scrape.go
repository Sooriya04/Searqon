package searqon

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// normalizeScrapeResult guarantees non-nil slices for safe range/length operations.
func normalizeScrapeResult(r *ScrapeResult) {
	if r == nil {
		return
	}
	if r.OutboundLinks == nil {
		r.OutboundLinks = make([]string, 0)
	}
	if r.Images == nil {
		r.Images = make([]ScrapedImage, 0)
	}
	if r.Chunks == nil {
		r.Chunks = make([]Chunk, 0)
	}
	if r.Headings == nil {
		r.Headings = make([]Heading, 0)
	}
	if r.Metadata.OutboundLinks == nil {
		r.Metadata.OutboundLinks = make([]string, 0)
	}
}

// Scrape extracts single web page content with anti-bot escalation.
func (c *Client) Scrape(ctx context.Context, req *ScrapeRequest) (*ScrapeResult, error) {
	if req == nil {
		return nil, errors.New("scrape request cannot be nil")
	}
	if strings.TrimSpace(req.URL) == "" {
		return nil, errors.New("scrape target URL cannot be empty")
	}

	clone := *req
	if clone.Format == "" {
		clone.Format = "markdown"
	}

	resp, err := doRequest[ScrapeResult](ctx, c, http.MethodPost, "/scrape", &clone, nil)
	if err != nil {
		return nil, err
	}

	normalizeScrapeResult(resp)
	return resp, nil
}

// ScrapeChunked extracts page content and returns pre-computed semantic chunks.
func (c *Client) ScrapeChunked(ctx context.Context, req *ScrapeRequest) (*ScrapeResult, error) {
	if req == nil {
		return nil, errors.New("chunked scrape request cannot be nil")
	}
	if strings.TrimSpace(req.URL) == "" {
		return nil, errors.New("chunked scrape target URL cannot be empty")
	}

	clone := *req
	if clone.Format == "" {
		clone.Format = "markdown"
	}
	clone.Chunk = true

	resp, err := doRequest[ScrapeResult](ctx, c, http.MethodPost, "/scrape/chunked", &clone, nil)
	if err != nil {
		return nil, err
	}

	normalizeScrapeResult(resp)
	return resp, nil
}

// BatchScrape concurrently scrapes multiple URLs up to server limits.
func (c *Client) BatchScrape(ctx context.Context, req *BatchScrapeRequest) ([]ScrapeResult, error) {
	if req == nil {
		return nil, errors.New("batch scrape request cannot be nil")
	}
	if len(req.URLs) == 0 {
		return nil, errors.New("batch scrape URLs list cannot be empty")
	}

	clone := *req
	if clone.Format == "" {
		clone.Format = "markdown"
	}

	resp, err := doRequest[[]ScrapeResult](ctx, c, http.MethodPost, "/scrape/batch", &clone, nil)
	if err != nil {
		return nil, err
	}

	results := *resp
	if results == nil {
		results = make([]ScrapeResult, 0)
	}
	for i := range results {
		normalizeScrapeResult(&results[i])
	}

	return results, nil
}

// Extract parses specific elements using CSS selectors or structured markdown extraction.
func (c *Client) Extract(ctx context.Context, req *ExtractRequest) (*ExtractResponse, error) {
	if req == nil {
		return nil, errors.New("extract request cannot be nil")
	}
	if strings.TrimSpace(req.URL) == "" {
		return nil, errors.New("extract target URL cannot be empty")
	}

	resp, err := doRequest[ExtractResponse](ctx, c, http.MethodPost, "/extract", req, nil)
	if err != nil {
		return nil, err
	}

	if resp.Headings == nil {
		resp.Headings = make([]Heading, 0)
	}
	if resp.Data == nil {
		resp.Data = make(map[string]string)
	}

	return resp, nil
}

// Map maps all discovered links under a target URL or domain.
func (c *Client) Map(ctx context.Context, req *MapRequest) (*MapResult, error) {
	if req == nil {
		return nil, errors.New("map request cannot be nil")
	}
	if strings.TrimSpace(req.URL) == "" {
		return nil, errors.New("map target URL cannot be empty")
	}

	resp, err := doRequest[MapResult](ctx, c, http.MethodPost, "/map", req, nil)
	if err != nil {
		return nil, err
	}

	if resp.Links == nil {
		resp.Links = make([]MapLink, 0)
	}

	return resp, nil
}

// Crawl recursively crawls and extracts pages up to specified depth and page limits.
func (c *Client) Crawl(ctx context.Context, req *CrawlRequest) (*CrawlResult, error) {
	if req == nil {
		return nil, errors.New("crawl request cannot be nil")
	}
	if strings.TrimSpace(req.URL) == "" {
		return nil, errors.New("crawl target URL cannot be empty")
	}

	clone := *req
	clone.Stream = false

	resp, err := doRequest[CrawlResult](ctx, c, http.MethodPost, "/crawl", &clone, nil)
	if err != nil {
		return nil, err
	}

	if resp.Pages == nil {
		resp.Pages = make([]ScrapeResult, 0)
	}
	for i := range resp.Pages {
		normalizeScrapeResult(&resp.Pages[i])
	}

	return resp, nil
}
