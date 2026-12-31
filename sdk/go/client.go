package searqon

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the default local endpoint for Searqon.
	DefaultBaseURL = "http://localhost:7493"

	// DefaultUserAgent is the client identifier sent in HTTP headers.
	DefaultUserAgent = "Searqon-Go-SDK/0.1.0"

	// DefaultTimeout is the standard HTTP request timeout.
	DefaultTimeout = 30 * time.Second
)

// Option configures a Searqon Client.
type Option func(*Client)

// Client is the official Go client for the Searqon Web Intelligence Engine.
type Client struct {
	baseURL    string
	apiKey     string
	searxngURL string
	httpClient *http.Client
	userAgent  string
	timeout    time.Duration
	hasTimeout bool
}

// WithBaseURL overrides the base URL of the Searqon server.
func WithBaseURL(rawURL string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(strings.TrimSpace(rawURL), "/")
	}
}

// WithAPIKey sets the bearer token for authenticated requests.
func WithAPIKey(key string) Option {
	return func(c *Client) {
		c.apiKey = strings.TrimSpace(key)
	}
}

// WithSearXNGURL sets the global SearXNG instance URL forwarded via the X-Searxng-URL header.
func WithSearXNGURL(rawURL string) Option {
	return func(c *Client) {
		c.searxngURL = strings.TrimRight(strings.TrimSpace(rawURL), "/")
	}
}

// WithHTTPClient overrides the default HTTP client.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client != nil {
			c.httpClient = client
		}
	}
}

// WithTimeout sets a custom timeout on the client's HTTP client without mutating a shared *http.Client.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		c.timeout = timeout
		c.hasTimeout = true
	}
}

// WithUserAgent overrides the default User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		c.userAgent = strings.TrimSpace(ua)
	}
}

// NewClient creates a new Searqon API client with the given functional options.
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		baseURL:   DefaultBaseURL,
		userAgent: DefaultUserAgent,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}

	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}

	// Validate baseURL format
	u, err := url.Parse(c.baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid base URL %q: scheme must be http or https with host", c.baseURL)
	}

	// If searxngURL is provided, validate it
	if c.searxngURL != "" {
		su, err := url.Parse(c.searxngURL)
		if err != nil || (su.Scheme != "http" && su.Scheme != "https") || su.Host == "" {
			return nil, fmt.Errorf("invalid searxng URL %q: scheme must be http or https with host", c.searxngURL)
		}
	}

	if c.httpClient == nil {
		timeout := DefaultTimeout
		if c.hasTimeout {
			timeout = c.timeout
		}
		c.httpClient = &http.Client{
			Timeout: timeout,
		}
	} else if c.hasTimeout {
		copied := *c.httpClient
		copied.Timeout = c.timeout
		c.httpClient = &copied
	}

	return c, nil
}

// BaseURL returns the configured base URL.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// SearXNGURL returns the configured SearXNG URL.
func (c *Client) SearXNGURL() string {
	return c.searxngURL
}

// UserAgent returns the configured User-Agent string.
func (c *Client) UserAgent() string {
	return c.userAgent
}

// HTTPClient returns the underlying *http.Client.
func (c *Client) HTTPClient() *http.Client {
	return c.httpClient
}
