package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Sooriya04/Searqon/sdk/go"
)

func main() {
	client, err := searqon.NewClient(
		searqon.WithBaseURL("http://localhost:7493"),
	)
	if err != nil {
		log.Fatalf("failed to create client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	targetURL := "https://example.com"
	outputPath := "rendered_document.pdf"

	fmt.Printf("Rendering %s to PDF...\n", targetURL)
	file, err := os.Create(outputPath)
	if err != nil {
		log.Fatalf("failed to create output file: %v", err)
	}
	defer file.Close()

	err = client.RenderPDFToWriter(ctx, &searqon.PDFRequest{
		URL: targetURL,
	}, file)
	if err != nil {
		log.Fatalf("RenderPDFToWriter failed: %v", err)
	}

	fi, err := file.Stat()
	if err != nil {
		log.Fatalf("failed to stat output file: %v", err)
	}

	fmt.Printf("Successfully rendered PDF: %s (%d bytes)\n", outputPath, fi.Size())
	// Cleanup example file
	_ = os.Remove(outputPath)
}
