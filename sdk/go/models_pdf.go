package searqon

// PDFRequest parameters for rendering a target web page as a PDF document.
type PDFRequest struct {
	URL    string `json:"url"`
	Format string `json:"format,omitempty"` // Defaults to "pdf"
}

// ScreenshotRequest is a backward-compatible type alias for PDFRequest.
type ScreenshotRequest = PDFRequest
