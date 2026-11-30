package searqon

import (
	"encoding/json"
	"time"
)

// ScrapedImage holds details about an extracted image.
type ScrapedImage struct {
	URL string `json:"url"`
	Alt string `json:"alt,omitempty"`
}

// ScrapeRequest parameters for single URL or chunked scraping.
type ScrapeRequest struct {
	URL           string `json:"url"`
	Format        string `json:"format,omitempty"` // "markdown" | "text" | "html"
	BypassCache   bool   `json:"bypass_cache,omitempty"`
	MaxWords      int    `json:"max_words,omitempty"`
	MaxTokens     int    `json:"max_tokens,omitempty"`
	TokenLimit    int    `json:"token_limit,omitempty"`
	Chunk         bool   `json:"chunk,omitempty"`
	ExtractSchema string `json:"extract_schema,omitempty"`
	StealthLevel  string `json:"stealth_level,omitempty"` // "auto", "fast_http", "spoofed_headers", "headless", "proxy"
}

// ScrapeResult represents the extracted content and metadata of a scraped page.
type ScrapeResult struct {
	Title            string           `json:"title"`
	Content          string           `json:"content"`
	Markdown         string           `json:"markdown,omitempty"`
	URL              string           `json:"url"`
	WordCount        int              `json:"wordCount"`
	StartTime        string           `json:"startTime"`
	EndTime          string           `json:"endTime"`
	Duration         int64            `json:"duration"`
	Error            string           `json:"error,omitempty"`
	CanonicalURL     string           `json:"canonicalUrl,omitempty"`
	Domain           string           `json:"domain"`
	Description      string           `json:"description,omitempty"`
	Author           string           `json:"author,omitempty"`
	PublishedAt      *time.Time       `json:"publishedAt,omitempty"`
	Language         string           `json:"language,omitempty"`
	OutboundLinks    []string         `json:"outboundLinks"`
	StatusCode       int              `json:"statusCode,omitempty"`
	ContentType      string           `json:"contentType,omitempty"`
	Scraped          bool             `json:"scraped"`
	ExtractionMethod string           `json:"extractionMethod,omitempty"`
	FetchDurationMS  int              `json:"fetchDurationMs,omitempty"`
	Images           []ScrapedImage   `json:"images"`
	Chunks           []Chunk          `json:"chunks"`
	RenderMethod     string           `json:"render_method,omitempty"`
	EscalationTier   string           `json:"escalation_tier,omitempty"`
	BotDetected      bool             `json:"bot_detected,omitempty"`
	ScrapedAt        string           `json:"scraped_at,omitempty"`
	Cached           bool             `json:"cached"`
	ContentHash      string           `json:"content_hash,omitempty"`
	ContentChanged   bool             `json:"content_changed"`
	Metadata         DocumentMetadata `json:"metadata,omitempty"`
	StructuredData   json.RawMessage  `json:"structured_data,omitempty"`
	TokenEstimate    int              `json:"token_estimate,omitempty"`
	Headings         []Heading        `json:"headings"`
	Outline          string           `json:"outline,omitempty"`
	IsTruncated      bool             `json:"is_truncated"`
}

// BatchScrapeRequest parameters for multi-URL concurrent scraping.
type BatchScrapeRequest struct {
	URLs         []string `json:"urls"`
	Format       string   `json:"format,omitempty"`
	BypassCache  bool     `json:"bypass_cache,omitempty"`
	MaxWords     int      `json:"max_words,omitempty"`
	StealthLevel string   `json:"stealth_level,omitempty"`
}

// ExtractRequest parameters for structured CSS selector or schema extraction.
type ExtractRequest struct {
	URL         string            `json:"url"`
	Selectors   map[string]string `json:"selectors,omitempty"`
	Schema      string            `json:"schema,omitempty"`
	BypassCache bool              `json:"bypass_cache,omitempty"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	TokenLimit  int               `json:"token_limit,omitempty"`
}

// ExtractResponse represents extracted key-value data and page structure.
type ExtractResponse struct {
	Title         string            `json:"title"`
	URL           string            `json:"url"`
	Markdown      string            `json:"markdown,omitempty"`
	TokenEstimate int               `json:"token_estimate"`
	Headings      []Heading         `json:"headings"`
	Outline       string            `json:"outline,omitempty"`
	IsTruncated   bool              `json:"is_truncated"`
	Data          map[string]string `json:"data,omitempty"`
	Structured    json.RawMessage   `json:"structured_data,omitempty"`
	ContentHash   string            `json:"content_hash,omitempty"`
	FetchedAt     string            `json:"fetched_at,omitempty"`
}

// MapRequest parameters for sitemap/link discovery.
type MapRequest struct {
	URL   string `json:"url"`
	Limit int    `json:"limit,omitempty"`
}

// MapLink is a discovered link URL and its anchor title.
type MapLink struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// MapResult represents discovered links on a target domain.
type MapResult struct {
	SourceURL string    `json:"sourceUrl"`
	Links     []MapLink `json:"links"`
	Count     int       `json:"count"`
	Duration  int64     `json:"duration"`
	Error     string    `json:"error,omitempty"`
}

// CrawlRequest parameters for recursive web crawling.
type CrawlRequest struct {
	URL      string `json:"url"`
	Limit    int    `json:"limit,omitempty"`
	Depth    int    `json:"depth,omitempty"`
	MaxDepth int    `json:"max_depth,omitempty"`
	Format   string `json:"format,omitempty"`
	Stream   bool   `json:"stream,omitempty"`
	MaxWords int    `json:"max_words,omitempty"`
}

// CrawlResult holds all crawled pages under a domain.
type CrawlResult struct {
	SourceURL string         `json:"sourceUrl"`
	Pages     []ScrapeResult `json:"pages"`
	Total     int            `json:"total"`
	Duration  int64          `json:"duration"`
	Error     string         `json:"error,omitempty"`
}
