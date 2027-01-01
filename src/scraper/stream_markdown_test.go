package scraper

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestStreamMarkdownBasic(t *testing.T) {
	htmlInput := `
		<!DOCTYPE html>
		<html>
		<head>
			<title>Ignore Me</title>
			<style>body { color: red; }</style>
			<script>console.log("secret");</script>
		</head>
		<body>
			<h1>Searqon Web Engine</h1>
			<p>Searqon is a <strong>fast</strong> and <em>stealthy</em> web intelligence platform.</p>
			<h2>Features</h2>
			<ul>
				<li>Zero external dependencies</li>
				<li>Dual native protocols: <a href="https://example.com/utcp">UTCP</a> and MCP</li>
			</ul>
			<ol>
				<li>Discovery</li>
				<li>Scraping</li>
				<li>Synthesis</li>
			</ol>
			<pre><code>func main() {
    fmt.Println("Hello Searqon")
}</code></pre>
			<blockquote>High performance with zero bloat.</blockquote>
		</body>
		</html>
	`

	md, truncated, err := ConvertHTMLToMarkdownStream(strings.NewReader(htmlInput), "", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if truncated {
		t.Fatalf("expected truncated=false, got true")
	}

	expectedParts := []string{
		"# Searqon Web Engine",
		"Searqon is a **fast** and *stealthy* web intelligence platform.",
		"## Features",
		"* Zero external dependencies",
		"* Dual native protocols: [UTCP](https://example.com/utcp) and MCP",
		"1. Discovery",
		"2. Scraping",
		"3. Synthesis",
		"```\nfunc main() {\n    fmt.Println(\"Hello Searqon\")\n}\n```",
		"> High performance with zero bloat.",
	}

	for _, part := range expectedParts {
		if !strings.Contains(md, part) {
			t.Errorf("markdown missing expected substring: %q\nFull output:\n%s", part, md)
		}
	}

	// Ensure script and style were stripped
	if strings.Contains(md, "secret") || strings.Contains(md, "color: red") {
		t.Errorf("script or style content was not skipped: %s", md)
	}
}

func TestStreamMarkdownTables(t *testing.T) {
	htmlInput := `
		<table>
			<thead>
				<tr>
					<th>Engine</th>
					<th>Speed</th>
					<th>Memory</th>
				</tr>
			</thead>
			<tbody>
				<tr>
					<td>Searqon</td>
					<td>Sub-10ms</td>
					<td>8 MB</td>
				</tr>
				<tr>
					<td>Chromium</td>
					<td>150ms</td>
					<td>250 MB</td>
				</tr>
			</tbody>
		</table>
	`

	md, truncated, err := ConvertHTMLToMarkdownStream(strings.NewReader(htmlInput), "", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if truncated {
		t.Fatalf("expected truncated=false")
	}

	if !strings.Contains(md, "| Engine | Speed | Memory |") {
		t.Errorf("table header missing: %s", md)
	}
	if !strings.Contains(md, "| --- | --- | --- |") {
		t.Errorf("table separator missing: %s", md)
	}
	if !strings.Contains(md, "| Searqon | Sub-10ms | 8 MB |") {
		t.Errorf("table row 1 missing: %s", md)
	}
	if !strings.Contains(md, "| Chromium | 150ms | 250 MB |") {
		t.Errorf("table row 2 missing: %s", md)
	}
}

func TestStreamMarkdownBoundedTruncation(t *testing.T) {
	longHTML := `<h1>Title</h1><p>` + strings.Repeat("Lorem ipsum dolor sit amet, consectetur adipiscing elit. ", 100) + `</p>`

	maxBytes := 120
	md, truncated, err := ConvertHTMLToMarkdownStream(strings.NewReader(longHTML), "", maxBytes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !truncated {
		t.Fatalf("expected truncated=true, got false")
	}
	if !strings.Contains(md, "[truncated]") {
		t.Errorf("expected [truncated] marker in output: %s", md)
	}
	// Content length before marker should not exceed maxBytes by more than marker overhead
	contentWithoutMarker := strings.TrimSuffix(md, defaultTruncationMarker)
	if len(contentWithoutMarker) > maxBytes+10 {
		t.Errorf("output content exceeds maxBytes (%d): %d", maxBytes, len(contentWithoutMarker))
	}
}

func TestStreamMarkdownManualCheck(t *testing.T) {
	sampleHTML := `
	<div class="main-content">
		<h1>Searqon Architecture Overview</h1>
		<p>Searqon is an <strong>agentic</strong> web retrieval layer. It provides <em>real-time</em> search and anti-bot scraping.</p>
		
		<h3>Protocol Matrix</h3>
		<table>
			<tr>
				<th>Protocol</th>
				<th>Transport</th>
				<th>Latency</th>
			</tr>
			<tr>
				<td>UTCP</td>
				<td>HTTP/SSE</td>
				<td>Sub-10ms</td>
			</tr>
			<tr>
				<td>MCP</td>
				<td>Stdio/SSE</td>
				<td>15ms</td>
			</tr>
		</table>

		<h3>Nested Pipeline Steps</h3>
		<ul>
			<li>Input Phase
				<ul>
					<li>URL normalization</li>
					<li>SSRF filter</li>
				</ul>
			</li>
			<li>Retrieval Phase
				<ol>
					<li>Fast HTTP</li>
					<li>Headless fallback</li>
				</ol>
			</li>
		</ul>

		<h3>Code Example</h3>
		<pre><code class="language-go">func StreamPipeline(r io.Reader) string {
    return "done"
}</code></pre>

		<p>For more details, visit <a href="https://searqon.dev/docs">Searqon Documentation</a>.</p>
	</div>
	`

	output, truncated, err := ConvertHTMLToMarkdownStream(strings.NewReader(sampleHTML), "", 0)
	if err != nil {
		t.Fatalf("conversion error: %v", err)
	}

	t.Logf("\n--- MANUAL CHECK OUTPUT (FULL) ---\n%s\n--- END FULL --- (truncated: %v)\n", output, truncated)

	// Now check bounded output (e.g. 150 bytes limit)
	boundedOut, isTrunc, err := ConvertHTMLToMarkdownStream(strings.NewReader(sampleHTML), "", 150)
	if err != nil {
		t.Fatalf("bounded error: %v", err)
	}
	t.Logf("\n--- MANUAL CHECK OUTPUT (BOUNDED 150 BYTES) ---\n%s\n--- END BOUNDED --- (truncated: %v)\n", boundedOut, isTrunc)
}

func TestStreamMarkdownMustFixEdgeCases(t *testing.T) {
	// Must Fix 1: Nested formatting inside link
	linkHTML := `<a href="https://example.com"><strong>Bold</strong> and <em>Italic</em> Link</a>`
	mdLink, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(linkHTML), "", 0)
	if err != nil {
		t.Fatalf("link test error: %v", err)
	}
	expectedLink := `[**Bold** and *Italic* Link](https://example.com)`
	if mdLink != expectedLink {
		t.Errorf("nested format in link failed: expected %q, got %q", expectedLink, mdLink)
	}

	// Must Fix 2: Image link preserves anchor URL
	imgLinkHTML := `<a href="https://example.com/dest"><img src="logo.png" alt="Company Logo"></a>`
	mdImgLink, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(imgLinkHTML), "", 0)
	if err != nil {
		t.Fatalf("image link error: %v", err)
	}
	expectedImgLink := `[![Company Logo](logo.png)](https://example.com/dest)`
	if mdImgLink != expectedImgLink {
		t.Errorf("image link failed: expected %q, got %q", expectedImgLink, mdImgLink)
	}

	// Must Fix 3: Tables with only <td> still generate GFM separator
	tableHTML := `<table><tr><td>Row 1</td><td>Val 1</td></tr><tr><td>Row 2</td><td>Val 2</td></tr></table>`
	mdTable, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(tableHTML), "", 0)
	if err != nil {
		t.Fatalf("table error: %v", err)
	}
	if !strings.Contains(mdTable, "| --- | --- |") {
		t.Errorf("table without <th> missing separator row: %s", mdTable)
	}

	// Should Fix 4: Code block preserves language tag
	codeHTML := `<pre><code class="language-python">print("hello")</code></pre>`
	mdCode, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(codeHTML), "", 0)
	if err != nil {
		t.Fatalf("code error: %v", err)
	}
	if !strings.Contains(mdCode, "```python\nprint(\"hello\")\n```") {
		t.Errorf("code language hint missing or malformed: %s", mdCode)
	}

	// Relative URL resolution test
	relHTML := `<p><a href="/blog/post-1">Article</a> and <img src="/assets/pic.png" alt="Pic"></p>`
	mdRel, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(relHTML), "https://searqon.dev/home/", 0)
	if err != nil {
		t.Fatalf("relative URL error: %v", err)
	}
	if !strings.Contains(mdRel, "[Article](https://searqon.dev/blog/post-1)") {
		t.Errorf("relative link was not resolved: %s", mdRel)
	}
	if !strings.Contains(mdRel, "![Pic](https://searqon.dev/assets/pic.png)") {
		t.Errorf("relative image was not resolved: %s", mdRel)
	}

	// Edge case: unclosed link at EOF
	unclosedHTML := `<p>Check out our <a href="https://example.com">documentation`
	mdUnclosed, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(unclosedHTML), "", 0)
	if err != nil {
		t.Fatalf("unclosed link error: %v", err)
	}
	if !strings.Contains(mdUnclosed, "[documentation](https://example.com)") {
		t.Errorf("unclosed link text was dropped at EOF: %s", mdUnclosed)
	}

	// Edge case: unclosed table at EOF
	unclosedTable := `<table><tr><td>Col 1</td><td>Col 2`
	mdTableEOF, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(unclosedTable), "", 0)
	if err != nil {
		t.Fatalf("unclosed table error: %v", err)
	}
	if !strings.Contains(mdTableEOF, "| Col 1 | Col 2 |") {
		t.Errorf("unclosed table row was dropped at EOF: %s", mdTableEOF)
	}

	// Edge case: nested <a> tags without </a>
	nestedA := `<a href="https://example.com/1">First <a href="https://example.com/2">Second</a>`
	mdNestedA, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(nestedA), "", 0)
	if err != nil {
		t.Fatalf("nested A error: %v", err)
	}
	if !strings.Contains(mdNestedA, "[First](https://example.com/1)") || !strings.Contains(mdNestedA, "[Second](https://example.com/2)") {
		t.Errorf("nested anchors did not preserve both links: %s", mdNestedA)
	}
}

func TestStreamMarkdown_HyperlinkInsideTableCell(t *testing.T) {
	htmlInput := `<table>
		<thead>
			<tr><th>Resource</th><th>Link</th></tr>
		</thead>
		<tbody>
			<tr>
				<td>Documentation</td>
				<td>Check <a href="https://example.com/docs">here</a> for details</td>
			</tr>
		</tbody>
	</table>`

	md, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(htmlInput), "", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedCell := "| Check [here](https://example.com/docs) for details |"
	if !strings.Contains(md, expectedCell) {
		t.Errorf("expected markdown table to contain %q, got:\n%s", expectedCell, md)
	}
}

func TestStreamMarkdown_ImageAttributesOrder(t *testing.T) {
	tests := []struct {
		name     string
		html     string
		expected string
	}{
		{
			name:     "Alt before src",
			html:     `<img alt="foo" src="bar.png">`,
			expected: `![foo](bar.png)`,
		},
		{
			name:     "Src before alt",
			html:     `<img src="bar.png" alt="foo">`,
			expected: `![foo](bar.png)`,
		},
		{
			name:     "Multiple attributes with alt first",
			html:     `<img alt="logo" class="header-img" src="https://example.com/logo.svg" width="100">`,
			expected: `![logo](https://example.com/logo.svg)`,
		},
		{
			name:     "Image without alt uses default image alt",
			html:     `<img src="test.jpg">`,
			expected: `![image](test.jpg)`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			md, _, err := ConvertHTMLToMarkdownStream(strings.NewReader(tt.html), "", 0)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(md, tt.expected) {
				t.Errorf("expected markdown to contain %q, got %q", tt.expected, md)
			}
		})
	}
}

func TestStreamMarkdown_BlockInsideLinkOrTableCellNoInfiniteLoop(t *testing.T) {
	cases := []struct {
		name     string
		html     string
		contains string
	}{
		{
			name:     "block element inside anchor",
			html:     `<p>Intro <a href="https://example.com/card"><div>Title</div><p>Body</p></a></p>`,
			contains: `[Title Body](https://example.com/card)`,
		},
		{
			name:     "block element inside table cell",
			html:     `<p>Before</p><table><tr><th>Col</th></tr><tr><td><p>Line 1</p><p>Line 2</p></td></tr></table>`,
			contains: `Line 1 Line 2`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			done := make(chan struct{})
			var md string
			var err error
			go func() {
				md, _, err = ConvertHTMLToMarkdownStream(strings.NewReader(tc.html), "", 0)
				close(done)
			}()

			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatalf("ConvertHTMLToMarkdownStream hung (infinite loop)")
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(md, tc.contains) {
				t.Errorf("expected %q in %q", tc.contains, md)
			}
		})
	}
}

func BenchmarkStreamMarkdown(b *testing.B) {
	htmlInput := `
		<div class="article">
			<h1>Streaming Markdown Benchmark</h1>
			<p>Testing single-pass state machine conversion without DOM tree building.</p>
			<ul>
				<li>Item 1 with <a href="https://example.com/1">link</a></li>
				<li>Item 2 with <strong>bold</strong> text</li>
			</ul>
			<table>
				<tr><th>Col A</th><th>Col B</th></tr>
				<tr><td>Val 1</td><td>Val 2</td></tr>
			</table>
		</div>
	`

	b.Run("StandardArticle", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _, _ = ConvertHTMLToMarkdownStream(strings.NewReader(htmlInput), "", 0)
		}
	})

	// Large 50KB payload with tables, nested anchors, and code blocks
	var largeBuf bytes.Buffer
	largeBuf.WriteString("<html><body><article>")
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&largeBuf, `
			<section>
				<h2>Section %d</h2>
				<p>Paragraph text explaining technical concept %d with <a href="https://example.com/%d">documentation link</a>.</p>
				<pre><code class="language-go">func Benchmark%d() { return }</code></pre>
				<table>
					<thead><tr><th>Key</th><th>Value</th><th>Status</th></tr></thead>
					<tbody>
						<tr><td>Metric %d</td><td>Value %d</td><td>OK</td></tr>
					</tbody>
				</table>
			</section>`, i, i, i, i, i, i)
	}
	largeBuf.WriteString("</article></body></html>")
	largeHTML := largeBuf.String()

	b.Run("LargeDoc_50KB_Unbounded", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _, _ = ConvertHTMLToMarkdownStream(strings.NewReader(largeHTML), "", 0)
		}
	})

	b.Run("LargeDoc_50KB_BoundedEarlyExit_4KB", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _, _ = ConvertHTMLToMarkdownStream(strings.NewReader(largeHTML), "", 4096)
		}
	})
}
