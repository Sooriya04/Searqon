package searqon

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// Search executes a multi-source search query with optional inline scraping and summarization.
func (c *Client) Search(ctx context.Context, req *SearchRequest) (*SearchResponse, error) {
	if req == nil {
		return nil, errors.New("search request cannot be nil")
	}
	if strings.TrimSpace(req.Query) == "" {
		return nil, errors.New("search query cannot be empty")
	}

	headers := make(map[string]string)
	targetSearxng := req.SearXNGURL
	if targetSearxng == "" {
		targetSearxng = c.searxngURL
	}
	if targetSearxng != "" {
		headers["X-Searxng-URL"] = targetSearxng
	}

	resp, err := doRequest[SearchResponse](ctx, c, http.MethodPost, "/search", req, headers)
	if err != nil {
		return nil, err
	}

	// Nil safety guards
	if resp.Results == nil {
		resp.Results = make([]SearchResult, 0)
	}
	for i := range resp.Results {
		if resp.Results[i].Headings == nil {
			resp.Results[i].Headings = make([]Heading, 0)
		}
		if resp.Results[i].Metadata.OutboundLinks == nil {
			resp.Results[i].Metadata.OutboundLinks = make([]string, 0)
		}
	}

	return resp, nil
}

// Pipeline executes the unified one-shot RAG pipeline (Search -> Scrape -> BM25 Chunking).
func (c *Client) Pipeline(ctx context.Context, req *PipelineRequest) (*PipelineResponse, error) {
	if req == nil {
		return nil, errors.New("pipeline request cannot be nil")
	}
	if strings.TrimSpace(req.Query) == "" {
		return nil, errors.New("pipeline query cannot be empty")
	}

	headers := make(map[string]string)
	targetSearxng := req.SearXNGURL
	if targetSearxng == "" {
		targetSearxng = c.searxngURL
	}
	if targetSearxng != "" {
		headers["X-Searxng-URL"] = targetSearxng
	}

	resp, err := doRequest[PipelineResponse](ctx, c, http.MethodPost, "/pipeline", req, headers)
	if err != nil {
		return nil, err
	}

	// Nil safety guards
	if resp.Sources == nil {
		resp.Sources = make([]PipelineSource, 0)
	}
	for i := range resp.Sources {
		if resp.Sources[i].Chunks == nil {
			resp.Sources[i].Chunks = make([]Chunk, 0)
		}
	}

	return resp, nil
}

// Health checks the Searqon server status and available endpoints.
func (c *Client) Health(ctx context.Context) (*HealthResponse, error) {
	resp, err := doRequest[HealthResponse](ctx, c, http.MethodGet, "/health", nil, nil)
	if err != nil {
		return nil, err
	}

	// Nil safety guards
	if resp.Endpoints == nil {
		resp.Endpoints = make([]string, 0)
	}

	return resp, nil
}
