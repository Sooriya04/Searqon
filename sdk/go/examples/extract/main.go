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
	)
	if err != nil {
		log.Fatalf("failed to create Searqon client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	fmt.Println("Extracting structured selectors from web page...")
	resp, err := client.Extract(ctx, &searqon.ExtractRequest{
		URL: "https://news.ycombinator.com",
		Selectors: map[string]string{
			"first_headline": ".titleline > a",
			"subtext":        ".subtext",
		},
	})
	if err != nil {
		log.Fatalf("Extract failed: %v", err)
	}

	fmt.Printf("Page Title: %s\n", resp.Title)
	fmt.Printf("Extracted Fields (%d):\n", len(resp.Data))
	for k, v := range resp.Data {
		fmt.Printf("  - %s: %s\n", k, v)
	}
}
