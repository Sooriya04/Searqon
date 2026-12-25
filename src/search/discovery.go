package search

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"

	"src/config"
	"src/models"
)

type discoveryEngine struct {
	name string
	fn   func(string, int) ([]models.SearchResult, error)
}

type engineCircuitBreaker struct {
	mu        sync.Mutex
	failures  int
	openUntil time.Time
}

func (cb *engineCircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	now := time.Now()
	if now.After(cb.openUntil) {
		// When the timeout expires, reset failures to allow half-open recovery trial
		if !cb.openUntil.IsZero() {
			cb.failures = 0
			cb.openUntil = time.Time{}
		}
		return true
	}
	return false
}

func (cb *engineCircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures = 0
	cb.openUntil = time.Time{}
}

func (cb *engineCircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures++
	if cb.failures >= 3 {
		cb.openUntil = time.Now().Add(30 * time.Second)
	}
}

var engineBreakersMu sync.Mutex
var engineBreakers = map[string]*engineCircuitBreaker{
	"searxng":    {},
	"wikipedia":  {},
	"arxiv":      {},
	"duckduckgo": {},
}

func getEngineBreaker(name string) *engineCircuitBreaker {
	engineBreakersMu.Lock()
	defer engineBreakersMu.Unlock()
	cb, ok := engineBreakers[name]
	if !ok {
		cb = &engineCircuitBreaker{}
		engineBreakers[name] = cb
	}
	return cb
}

type aggregatedResult struct {
	result     models.SearchResult
	score      float64
	sourceHits map[string]bool
}

func discoverSearchResults(query string, limit int, searxngURL ...string) ([]models.SearchResult, string) {
	return discoverSearchResultsWithIntent(query, limit, IntentGeneric, searxngURL...)
}

func discoverSearchResultsWithIntent(query string, limit int, intent SearchIntent, searxngURL ...string) ([]models.SearchResult, string) {
	queries := decomposeQueries(query)
	if len(queries) == 0 {
		queries = []string{query}
	}
	if len(queries) > 3 {
		queries = queries[:3]
	}

	var customSearXNG string
	if len(searxngURL) > 0 {
		customSearXNG = strings.TrimSpace(searxngURL[0])
	}

	cfg := config.Get()
	searxngEnabled := cfg.SearXNG.Enabled || customSearXNG != ""
	searxngFn := func(q string, lim int) ([]models.SearchResult, error) {
		return searchSearXNGWithURL(q, lim, customSearXNG)
	}

	var engines []discoveryEngine
	if intent == IntentAcademic {
		engines = append(engines, discoveryEngine{name: "arxiv", fn: searchArxiv})
		engines = append(engines, discoveryEngine{name: "wikipedia", fn: searchWikipedia})
		if searxngEnabled {
			engines = append(engines, discoveryEngine{name: "searxng", fn: searxngFn})
		}
		engines = append(engines, discoveryEngine{name: "duckduckgo", fn: searchDDGFallback})
	} else {
		if searxngEnabled {
			engines = append(engines, discoveryEngine{name: "searxng", fn: searxngFn})
		}
		engines = append(engines, discoveryEngine{name: "wikipedia", fn: searchWikipedia})
		engines = append(engines, discoveryEngine{name: "arxiv", fn: searchArxiv})
		engines = append(engines, discoveryEngine{name: "duckduckgo", fn: searchDDGFallback})
	}

	perEngineLimit := limit
	if perEngineLimit < 5 {
		perEngineLimit = 5
	}

	merged := make(map[string]*aggregatedResult)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, q := range queries {
		q := q
		for _, engine := range engines {
			engine := engine
			cb := getEngineBreaker(engine.name)
			if !cb.Allow() {
				continue
			}

			wg.Add(1)
			go func() {
				defer wg.Done()
				results, err := engine.fn(q, perEngineLimit)
				if err != nil || len(results) == 0 {
					cb.RecordFailure()
					return
				}
				cb.RecordSuccess()

				for idx, res := range results {
					key := normalizeDiscoveryURL(res.URL)
					if key == "" {
						continue
					}
					rrf := 1.0 / (60.0 + float64(idx+1))
					if intent == IntentAcademic && engine.name == "arxiv" {
						rrf *= 1.5
					}

					mu.Lock()
					entry, found := merged[key]
					if !found {
						entry = &aggregatedResult{
							result:     res,
							sourceHits: make(map[string]bool),
						}
						merged[key] = entry
					}
					entry.score += rrf
					entry.sourceHits[engine.name] = true
					if len(res.Title) > len(entry.result.Title) {
						entry.result.Title = res.Title
					}
					if len(res.Snippet) > len(entry.result.Snippet) {
						entry.result.Snippet = res.Snippet
					}
					if entry.result.Source == "" {
						entry.result.Source = engine.name
					}
					if !strings.Contains(entry.result.Source, engine.name) {
						entry.result.Source += "," + engine.name
					}
					mu.Unlock()
				}
			}()
		}
	}

	wg.Wait()

	if len(merged) == 0 {
		return nil, "none"
	}

	scored := make([]aggregatedResult, 0, len(merged))
	for _, entry := range merged {
		entry.result.URL = normalizeDiscoveryURL(entry.result.URL)
		entry.result.Source = "multi:" + entry.result.Source
		scored = append(scored, *entry)
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].result.Title < scored[j].result.Title
		}
		return scored[i].score > scored[j].score
	})

	out := make([]models.SearchResult, 0, minInt(limit, len(scored)))
	for _, entry := range scored {
		entry.result.Score = entry.score
		out = append(out, entry.result)
		if len(out) >= limit {
			break
		}
	}

	return out, "multi"
}

func cleanUnbalancedParens(s string) string {
	openCount := strings.Count(s, "(")
	closeCount := strings.Count(s, ")")
	if openCount == closeCount {
		return s
	}
	if openCount > closeCount {
		s = strings.ReplaceAll(s, "(", "")
	} else {
		s = strings.ReplaceAll(s, ")", "")
	}
	return strings.TrimSpace(s)
}

func splitIgnoringParens(s, sep string) []string {
	sepLower := strings.ToLower(sep)
	sLower := strings.ToLower(s)
	var parts []string
	start := 0
	parenDepth := 0
	inQuote := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			inQuote = !inQuote
		} else if !inQuote {
			if c == '(' {
				parenDepth++
			} else if c == ')' && parenDepth > 0 {
				parenDepth--
			}
		}

		if parenDepth == 0 && !inQuote && i+len(sep) <= len(s) {
			if sLower[i:i+len(sep)] == sepLower {
				part := strings.TrimSpace(s[start:i])
				if part != "" {
					parts = append(parts, part)
				}
				start = i + len(sep)
				i += len(sep) - 1
			}
		}
	}

	if start < len(s) {
		part := strings.TrimSpace(s[start:])
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func decomposeQueries(query string) []string {
	seen := map[string]bool{}
	add := func(q string, out *[]string) {
		q = cleanUnbalancedParens(q)
		q = strings.TrimSpace(q)
		q = strings.Trim(q, ",;|")
		if q == "" || seen[strings.ToLower(q)] {
			return
		}
		seen[strings.ToLower(q)] = true
		*out = append(*out, q)
	}

	var out []string
	add(query, &out)

	parts := splitQueryParts(query)
	for _, part := range parts {
		add(part, &out)
	}

	if len(out) == 0 {
		return []string{query}
	}
	return out
}

func splitQueryParts(query string) []string {
	separators := []string{" and ", " or ", " | ", ",", ";"}
	var current []string
	for _, sep := range separators {
		if strings.Contains(strings.ToLower(query), strings.ToLower(sep)) {
			parts := splitIgnoringParens(query, sep)
			for _, part := range parts {
				part = strings.TrimSpace(part)
				if part != "" {
					current = append(current, part)
				}
			}
		}
	}
	quoted := extractQuotedPhrases(query)
	current = append(current, quoted...)
	return current
}

func extractQuotedPhrases(query string) []string {
	var phrases []string
	inQuote := false
	var current strings.Builder
	for _, r := range query {
		switch r {
		case '"':
			if inQuote {
				phrase := strings.TrimSpace(current.String())
				if phrase != "" {
					phrases = append(phrases, phrase)
				}
				current.Reset()
				inQuote = false
			} else {
				inQuote = true
			}
		default:
			if inQuote {
				current.WriteRune(r)
			}
		}
	}
	return phrases
}

var trackingParamPrefixes = []string{
	"utm_",
	"ref_",
}

var trackingParamExact = map[string]bool{
	"fbclid":     true,
	"gclid":      true,
	"gbraid":     true,
	"wbraid":     true,
	"msclkid":    true,
	"ref":        true,
	"source":     true,
	"mc_cid":     true,
	"mc_eid":     true,
	"igshid":     true,
	"yclid":      true,
	"_hsenc":     true,
	"_hsmi":      true,
	"mkt_tok":    true,
	"trk":        true,
	"trackingId": true,
}

func isTrackingParam(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if trackingParamExact[lower] {
		return true
	}
	for _, prefix := range trackingParamPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func cleanTrackingParams(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	for key := range values {
		if isTrackingParam(key) {
			values.Del(key)
		}
	}
	return values.Encode()
}

func normalizeDiscoveryURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return strings.TrimRight(raw, "/")
	}
	parsed.Fragment = ""
	parsed.RawQuery = cleanTrackingParams(parsed.RawQuery)
	return strings.TrimRight(parsed.String(), "/")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var discoveryHTTPClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        50,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	},
}

func searchWikipedia(query string, limit int) ([]models.SearchResult, error) {
	params := url.Values{}
	params.Set("action", "query")
	params.Set("list", "search")
	params.Set("srsearch", query)
	params.Set("srlimit", fmt.Sprintf("%d", limit))
	params.Set("format", "json")
	params.Set("origin", "*")

	reqURL := "https://en.wikipedia.org/w/api.php?" + params.Encode()
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Searqon/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := discoveryHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wikipedia returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1*1024*1024))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Query struct {
			Search []struct {
				Title   string `json:"title"`
				Snippet string `json:"snippet"`
				PageID  int    `json:"pageid"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	out := make([]models.SearchResult, 0, limit)
	for _, item := range parsed.Query.Search {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		snippet := strings.TrimSpace(html.UnescapeString(stripHTMLMarkup(item.Snippet)))
		out = append(out, models.SearchResult{
			Title:   title,
			URL:     "https://en.wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(title, " ", "_")),
			Snippet: snippet,
			Source:  "wikipedia",
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

type arxivFeed struct {
	Entries []struct {
		Title   string `xml:"title"`
		ID      string `xml:"id"`
		Summary string `xml:"summary"`
	} `xml:"entry"`
}

func searchArxiv(query string, limit int) ([]models.SearchResult, error) {
	params := url.Values{}
	params.Set("search_query", "all:"+query)
	params.Set("start", "0")
	params.Set("max_results", fmt.Sprintf("%d", limit))

	reqURL := "https://export.arxiv.org/api/query?" + params.Encode()
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Searqon/1.0")

	resp, err := discoveryHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("arxiv returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}

	var feed arxivFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, err
	}

	out := make([]models.SearchResult, 0, limit)
	for _, entry := range feed.Entries {
		title := strings.TrimSpace(entry.Title)
		if title == "" || entry.ID == "" {
			continue
		}
		snippet := strings.TrimSpace(entry.Summary)
		if len(snippet) > 400 {
			snippet = snippet[:400]
		}
		out = append(out, models.SearchResult{
			Title:   title,
			URL:     entry.ID,
			Snippet: snippet,
			Source:  "arxiv",
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func stripHTMLMarkup(input string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader("<div>" + input + "</div>"))
	if err != nil || doc == nil {
		return input
	}
	return strings.TrimSpace(doc.Text())
}

