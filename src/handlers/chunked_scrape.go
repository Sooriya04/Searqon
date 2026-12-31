package handlers

import "net/http"

// ChunkedScrapeHandler returns a scrape response with chunking forced on.
func ChunkedScrapeHandler(w http.ResponseWriter, r *http.Request) {
	handleScrape(w, r, true)
}
