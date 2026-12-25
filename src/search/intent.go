package search

import (
	"strings"
)

type SearchIntent string

const (
	IntentNavigational SearchIntent = "navigational"
	IntentInformational SearchIntent = "informational"
	IntentAcademic      SearchIntent = "academic"
	IntentGeneric       SearchIntent = "generic"
)

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func containsKeyword(q, kw string) bool {
	pos := 0
	for {
		idx := strings.Index(q[pos:], kw)
		if idx == -1 {
			return false
		}
		start := pos + idx
		end := start + len(kw)
		leftOK := start == 0 || !isWordByte(q[start-1])
		rightOK := end == len(q) || !isWordByte(q[end])
		if leftOK && rightOK {
			return true
		}
		pos = start + 1
	}
}

// ClassifyIntent parses query terms to guess search intent.
func ClassifyIntent(query string) SearchIntent {
	q := strings.ToLower(query)

	academicKeywords := []string{
		"arxiv", "paper", "theorem", "doi", "research paper", "journal",
		"survey paper", "benchmark dataset", "proof", "citation",
	}

	navigationalKeywords := []string{
		"github", "reddit", "wikipedia", "twitter", "youtube", "login", "signin",
		"download", "homepage", "official site", "facebook", "linkedin",
	}

	informationalKeywords := []string{
		"how to", "what is", "why", "guide", "tutorial", "documentation",
		"install", "error", "failed", "setup", "explain", "difference between",
		"example", "api reference",
	}

	for _, kw := range academicKeywords {
		if containsKeyword(q, kw) {
			return IntentAcademic
		}
	}

	for _, kw := range navigationalKeywords {
		if containsKeyword(q, kw) {
			return IntentNavigational
		}
	}

	for _, kw := range informationalKeywords {
		if containsKeyword(q, kw) {
			return IntentInformational
		}
	}

	return IntentGeneric
}

// AdjustParamsByIntent modifies limit and scraping parameters based on user intent.
func AdjustParamsByIntent(intent SearchIntent, limit int, scrape bool) (int, bool) {
	if intent == IntentNavigational && limit <= 1 {
		return 1, scrape
	}
	if intent == IntentInformational && scrape {
		return limit, true
	}
	return limit, scrape
}
