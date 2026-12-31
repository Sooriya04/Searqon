package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"src/models"
	"src/scraper"
	"src/search"
	"src/utils"
)

func clampSearchLimit(limit int) int {
	if limit <= 0 {
		return 5
	}
	if limit > 50 {
		return 50
	}
	return limit
}

// SearchHandler handles the web search query pipeline.
func SearchHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var req models.SearchRequest
	defaultScrape := true

	if r.Method == http.MethodGet {
		req.Query = r.URL.Query().Get("q")
		if limStr := strings.TrimSpace(r.URL.Query().Get("limit")); limStr != "" {
			if n, err := strconv.Atoi(limStr); err == nil {
				req.Limit = n
			}
		}
		req.Limit = clampSearchLimit(req.Limit)
		if s := r.URL.Query().Get("scrape"); s == "false" {
			defaultScrape = false
		}
		if b := r.URL.Query().Get("bypass_cache"); b == "true" {
			req.BypassCache = true
		}
	} else if r.Method == http.MethodPost {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			utils.WriteError(w, http.StatusBadRequest, utils.ErrCodeInvalidJSON, "Invalid JSON body")
			return
		}
		req.Limit = clampSearchLimit(req.Limit)
		if req.Scrape != nil {
			defaultScrape = *req.Scrape
		}
	} else {
		utils.WriteError(w, http.StatusMethodNotAllowed, utils.ErrCodeMethodNotAllowed, "Method not allowed")
		return
	}

	if strings.TrimSpace(req.Query) == "" {
		utils.WriteError(w, http.StatusBadRequest, utils.ErrCodeMissingParam, "Query parameter 'q' is required")
		return
	}

	IncSearchRequests()

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = req.TokenLimit
	}

	searxngURL := req.SearXNGURL
	if searxngURL == "" {
		searxngURL = r.Header.Get("X-Searxng-URL")
	}
	if searxngURL == "" && r.URL != nil {
		searxngURL = r.URL.Query().Get("searxng_url")
	}

	result := search.RunSearchPipeline(req.Query, req.Limit, defaultScrape, req.BypassCache, req.MaxWords, maxTokens, req.Summarize, req.ExtractSchema, searxngURL)
	utils.WriteSuccess(w, result)
}

// ScrapeHandler handles scraping a single URL.
func ScrapeHandler(w http.ResponseWriter, r *http.Request) {
	handleScrape(w, r, false)
}

func handleScrape(w http.ResponseWriter, r *http.Request, forceChunk bool) {
	if r.Method != http.MethodPost {
		utils.WriteError(w, http.StatusMethodNotAllowed, utils.ErrCodeMethodNotAllowed, "Method not allowed")
		return
	}

	var req models.ScrapeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, utils.ErrCodeInvalidJSON, "Invalid JSON")
		return
	}
	if req.URL == "" {
		utils.WriteError(w, http.StatusBadRequest, utils.ErrCodeMissingParam, "URL is required")
		return
	}

	IncScrapeRequests()

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = req.TokenLimit
	}

	result, _ := scraper.ScrapeSingleURLWithOptionsContext(r.Context(), req.URL, scraper.ScrapeOptions{
		Format:        req.Format,
		BypassCache:   req.BypassCache,
		ExtractSchema: req.ExtractSchema,
		StealthLevel:  req.StealthLevel,
		MaxTokens:     maxTokens,
		MaxWords:      req.MaxWords,
	})
	if result.Error != "" || result.StructuredError != nil {
		writeScrapeError(w, result, "")
		return
	}
	if !forceChunk && !req.Chunk {
		result.Chunks = nil
	}

	utils.WriteSuccess(w, result)
}

func writeScrapeError(w http.ResponseWriter, res models.ScrapeResult, fallbackMsg string) {
	se := res.StructuredError
	if se == nil {
		se = models.ClassifyError(res.StatusCode, res.Content, fmt.Errorf("%s", res.Error))
	}
	if se == nil {
		msg := res.Error
		if fallbackMsg != "" {
			msg = fallbackMsg
		}
		se = &models.SearqonError{
			ErrorType:         models.ErrUpstreamUnavailable,
			StatusCode:        http.StatusBadGateway,
			Message:           msg,
			Retryable:         false,
			SuggestedFallback: models.FallbackLightpanda,
		}
	}
	utils.WriteSearqonError(w, se)
}

// HealthHandler returns API health status.
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	utils.WriteSuccess(w, map[string]interface{}{
		"status":    "ok",
		"engine":    "src",
		"endpoints": []string{"/search", "/scrape", "/scrape/chunked", "/scrape/batch", "/map", "/crawl", "/health", "/r/", "/pipeline", "/pdf"},
	})
}
