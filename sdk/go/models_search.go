package searqon

import (
	"encoding/json"
	"time"
)

// BoolPtr is a helper that returns a pointer to the given bool value.
func BoolPtr(b bool) *bool {
	return &b
}

// Heading represents a document heading with level, text, and URL slug anchor.
type Heading struct {
	Level  int    `json:"level"`
	Text   string `json:"text"`
	Anchor string `json:"anchor"`
}

// DocumentMetadata captures normalized page metadata for downstream agents.
type DocumentMetadata struct {
	Title         string          `json:"title,omitempty"`
	CanonicalURL  string          `json:"canonical_url,omitempty"`
	Description   string          `json:"description,omitempty"`
	Author        string          `json:"author,omitempty"`
	PublishedAt   *time.Time      `json:"published_at,omitempty"`
	Language      string          `json:"language,omitempty"`
	OutboundLinks []string        `json:"outbound_links,omitempty"`
	Structured    json.RawMessage `json:"structured,omitempty"`
}

// SearchResult represents a single discovered search result.
type SearchResult struct {
	Title         string           `json:"title"`
	URL           string           `json:"url"`
	Snippet       string           `json:"snippet"`
	Source        string           `json:"source"`
	Content       string           `json:"content,omitempty"`
	Markdown      string           `json:"markdown,omitempty"`
	Scraped       bool             `json:"scraped"`
	ScrapeError   string           `json:"scrape_error,omitempty"`
	Score         float64          `json:"score"`
	Metadata      DocumentMetadata `json:"metadata,omitempty"`
	TokenEstimate int              `json:"token_estimate,omitempty"`
	Headings      []Heading        `json:"headings,omitempty"`
	Outline       string           `json:"outline,omitempty"`
	IsTruncated   bool             `json:"is_truncated"`
	ContentHash   string           `json:"content_hash,omitempty"`
	FetchedAt     string           `json:"fetched_at,omitempty"`
}

// SearchRequest parameters for multi-source search query.
type SearchRequest struct {
	Query         string `json:"query"`
	Limit         int    `json:"limit,omitempty"`
	Scrape        *bool  `json:"scrape,omitempty"`
	BypassCache   bool   `json:"bypass_cache,omitempty"`
	MaxWords      int    `json:"max_words,omitempty"`
	MaxTokens     int    `json:"max_tokens,omitempty"`
	TokenLimit    int    `json:"token_limit,omitempty"`
	Summarize     bool   `json:"summarize,omitempty"`
	ExtractSchema string `json:"extract_schema,omitempty"`
	SearXNGURL    string `json:"searxng_url,omitempty"`
}

// SearchResponse is the final search aggregation response.
type SearchResponse struct {
	Query    string         `json:"query"`
	Results  []SearchResult `json:"results"`
	Total    int            `json:"total"`
	Duration int64          `json:"duration"`
	Provider string         `json:"provider"`
	Summary  string         `json:"summary,omitempty"`
}

// ChunkMetadata holds details for citations and attribution.
type ChunkMetadata struct {
	SourceURL   string `json:"source_url,omitempty"`
	SourceTitle string `json:"source_title,omitempty"`
	ChunkIndex  int    `json:"chunk_index"`
	ScrapedAt   string `json:"scraped_at,omitempty"`
}

// Chunk represents a pre-chunked window of text content.
type Chunk struct {
	Index      int           `json:"index"`
	Text       string        `json:"text"`
	TokenCount int           `json:"token_count"`
	WordCount  int           `json:"word_count"`
	BM25Score  float64       `json:"bm25_score,omitempty"`
	Metadata   ChunkMetadata `json:"metadata"`
}

// PipelineSource represents a scraped source returned in pipeline response.
type PipelineSource struct {
	URL          string  `json:"url"`
	Title        string  `json:"title"`
	RenderMethod string  `json:"render_method"`
	Cached       bool    `json:"cached"`
	Chunks       []Chunk `json:"chunks"`
}

// PipelineRequest is the request contract for the /pipeline endpoint.
type PipelineRequest struct {
	Query       string `json:"query"`
	MaxSources  int    `json:"max_sources,omitempty"`
	BypassCache bool   `json:"bypass_cache,omitempty"`
	SearXNGURL  string `json:"searxng_url,omitempty"`
}

// PipelineResponse is the stable JSON contract for RAG consumption.
type PipelineResponse struct {
	Query       string           `json:"query"`
	FetchedAt   string           `json:"fetched_at"`
	Sources     []PipelineSource `json:"sources"`
	TotalChunks int              `json:"total_chunks"`
	DurationMS  int64            `json:"duration_ms"`
	Context     string           `json:"context,omitempty"`
}

// HealthResponse represents the server health status.
type HealthResponse struct {
	Status    string   `json:"status"`
	Engine    string   `json:"engine"`
	Endpoints []string `json:"endpoints"`
}
