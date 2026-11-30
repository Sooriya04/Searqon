package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Sooriya04/Searqon/sdk/go"
)

func main() {
	client, err := searqon.NewClient(
		searqon.WithBaseURL("http://localhost:7493"),
		searqon.WithTimeout(15*time.Second),
	)
	if err != nil {
		log.Fatalf("failed to initialize Searqon client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	fmt.Println("Searching Searqon...")
	resp, err := client.Search(ctx, &searqon.SearchRequest{
		Query:     "golang autonomous agents net/http",
		Limit:     3,
		Scrape:    searqon.BoolPtr(true),
		Summarize: true,
	})
	if err != nil {
		if searqon.IsConnectionError(err) {
			log.Fatalf("Searqon server not reachable at %s: %v", client.BaseURL(), err)
		}
		log.Fatalf("search failed: %v", err)
	}

	fmt.Printf("\nFound %d results in %dms (Provider: %s)\n", resp.Total, resp.Duration, resp.Provider)
	if resp.Summary != "" {
		fmt.Printf("Summary: %s\n\n", resp.Summary)
	}

	for i, res := range resp.Results {
		fmt.Printf("[%d] %s (Score: %.2f)\n    URL: %s\n", i+1, res.Title, res.Score, res.URL)
		if res.Snippet != "" {
			fmt.Printf("    Snippet: %s\n", res.Snippet)
		}
		if res.Scraped {
			fmt.Printf("    Scraped: %d chars markdown, %d headings\n", len(res.Markdown), len(res.Headings))
		}
	}
}
