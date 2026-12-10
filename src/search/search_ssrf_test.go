package search

import "testing"

func TestSearchSearXNGWithURLRejectsSSRF(t *testing.T) {
	ssrfURLs := []string{
		"http://169.254.169.254/latest/meta-data",
		"http://127.0.0.1:6379",
		"file:///etc/passwd",
	}

	for _, u := range ssrfURLs {
		_, err := searchSearXNGWithURL("test", 5, u)
		if err == nil {
			t.Fatalf("expected SSRF error for customURL %q, got nil", u)
		}
	}
}
