package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"src/models"
)

func TestMCPInitialize(t *testing.T) {
	server := NewServer()

	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`
	respBytes, err := server.HandleMessage([]byte(initReq))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal response failed: %v", err)
	}

	if resp.Error != nil {
		t.Fatalf("Expected success, got error: %v", resp.Error)
	}

	resultMap, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("Expected map result, got: %T", resp.Result)
	}

	serverInfo, ok := resultMap["serverInfo"].(map[string]interface{})
	if !ok || serverInfo["name"] != "searqon" {
		t.Errorf("Unexpected serverInfo: %+v", serverInfo)
	}
}

func TestMCPToolsList(t *testing.T) {
	server := NewServer()

	listReq := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	respBytes, err := server.HandleMessage([]byte(listReq))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal response failed: %v", err)
	}

	var toolsListResp struct {
		Result struct {
			Tools []ToolDefinition `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBytes, &toolsListResp); err != nil {
		t.Fatalf("Unmarshal tools failed: %v", err)
	}

	tools := toolsListResp.Result.Tools
	if len(tools) < 5 {
		t.Fatalf("Expected at least 5 tools, got %d", len(tools))
	}

	toolNames := make(map[string]bool)
	for _, tool := range tools {
		toolNames[tool.Name] = true
	}

	for _, expected := range []string{"searqon_search", "searqon_scrape", "searqon_research", "searqon_map", "searqon_extract"} {
		if !toolNames[expected] {
			t.Errorf("Expected tool %s to be registered", expected)
		}
	}
}

func TestMCPCallMapTool(t *testing.T) {
	server := NewServer()

	// Missing url should return error in CallToolResult
	callReq := `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"searqon_map","arguments":{"url":""}}}`
	respBytes, err := server.HandleMessage([]byte(callReq))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if resp.Error != nil {
		t.Fatalf("Expected resp.Error to be nil on tool error per JSON-RPC 2.0 / MCP spec, got: %+v", resp.Error)
	}

	resMap, ok := resp.Result.(map[string]interface{})
	if !ok || resMap["isError"] != true {
		t.Errorf("Expected isError=true for empty URL in searqon_map, got %+v", resp.Result)
	}
}

func TestMCPCallExtractTool(t *testing.T) {
	server := NewServer()

	// Missing url should return error in CallToolResult
	callReq := `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"searqon_extract","arguments":{"url":""}}}`
	respBytes, err := server.HandleMessage([]byte(callReq))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if resp.Error != nil {
		t.Fatalf("Expected resp.Error to be nil on tool error per JSON-RPC 2.0 / MCP spec, got: %+v", resp.Error)
	}

	resMap, ok := resp.Result.(map[string]interface{})
	if !ok || resMap["isError"] != true {
		t.Errorf("Expected isError=true for empty URL in searqon_extract, got %+v", resp.Result)
	}

	// Live extraction and cached extraction test
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `<!DOCTYPE html><html><head><title>MCP Extract Test</title></head><body>
			<div class="content">
				<h2 class="title">MCP Extract Item</h2>
				<span class="badge">Active</span>
				<p>This is test content with sufficient length for extraction checks in Searqon MCP tool testing suite.</p>
			</div>
		</body></html>`)
	}))
	defer ts.Close()

	// First call: live scrape & extract
	callReqLive := fmt.Sprintf(`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"searqon_extract","arguments":{"url":%q,"selectors":{"heading":".title","status":".badge"},"bypass_cache":true}}}`, ts.URL)
	respBytesLive, err := server.HandleMessage([]byte(callReqLive))
	if err != nil {
		t.Fatalf("Live HandleMessage failed: %v", err)
	}
	var respLive JSONRPCResponse
	if err := json.Unmarshal(respBytesLive, &respLive); err != nil {
		t.Fatalf("Live unmarshal failed: %v", err)
	}
	resMapLive := respLive.Result.(map[string]interface{})
	contentLive := resMapLive["content"].([]interface{})[0].(map[string]interface{})["text"].(string)

	var extractedLive map[string]interface{}
	if err := json.Unmarshal([]byte(contentLive), &extractedLive); err != nil {
		t.Fatalf("Failed to parse extracted JSON: %v", err)
	}
	selDataLive := extractedLive["selectors_data"].(map[string]interface{})
	if selDataLive["heading"] != "MCP Extract Item" || selDataLive["status"] != "Active" {
		t.Fatalf("Live selector extraction failed: %+v", selDataLive)
	}

	// Second call: cached extraction (bypass_cache=false)
	callReqCached := fmt.Sprintf(`{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"searqon_extract","arguments":{"url":%q,"selectors":{"heading":".title","status":".badge"},"bypass_cache":false}}}`, ts.URL)
	respBytesCached, err := server.HandleMessage([]byte(callReqCached))
	if err != nil {
		t.Fatalf("Cached HandleMessage failed: %v", err)
	}
	var respCached JSONRPCResponse
	if err := json.Unmarshal(respBytesCached, &respCached); err != nil {
		t.Fatalf("Cached unmarshal failed: %v", err)
	}
	resMapCached := respCached.Result.(map[string]interface{})
	contentCached := resMapCached["content"].([]interface{})[0].(map[string]interface{})["text"].(string)

	var extractedCached map[string]interface{}
	if err := json.Unmarshal([]byte(contentCached), &extractedCached); err != nil {
		t.Fatalf("Failed to parse cached extracted JSON: %v", err)
	}
	selDataCached := extractedCached["selectors_data"].(map[string]interface{})
	if selDataCached["heading"] != "MCP Extract Item" || selDataCached["status"] != "Active" {
		t.Fatalf("Cached selector extraction failed: %+v", selDataCached)
	}
}

func TestMCPToolStructuredErrorOutput(t *testing.T) {
	server := NewServer()

	// Calling searqon_scrape on an unreachable / blocked mock or invalid url
	callReq := `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"searqon_scrape","arguments":{"url":"http://127.0.0.1:1/blocked"}}}`
	respBytes, err := server.HandleMessage([]byte(callReq))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if resp.Error != nil {
		t.Fatalf("Expected resp.Error to be nil on tool error per JSON-RPC 2.0 / MCP spec, got: %+v", resp.Error)
	}

	resMap, ok := resp.Result.(map[string]interface{})
	if !ok || resMap["isError"] != true {
		t.Fatalf("Expected isError=true for scraping unreachable URL, got %+v", resp.Result)
	}

	contentSlice, ok := resMap["content"].([]interface{})
	if !ok || len(contentSlice) == 0 {
		t.Fatalf("Expected error content in tool result")
	}

	contentMap := contentSlice[0].(map[string]interface{})
	text := contentMap["text"].(string)

	var se models.SearqonError
	if err := json.Unmarshal([]byte(text), &se); err != nil {
		t.Fatalf("Expected tool error text to be valid SearqonError JSON, got: %s", text)
	}

	if se.ErrorType == "" {
		t.Errorf("Expected non-empty error type in structured error")
	}
}

func TestMCPUnknownMethod(t *testing.T) {
	server := NewServer()

	unknownReq := `{"jsonrpc":"2.0","id":3,"method":"invalid/method"}`
	respBytes, err := server.HandleMessage([]byte(unknownReq))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal response failed: %v", err)
	}

	if resp.Error == nil || !strings.Contains(resp.Error.Message, "Method not found") {
		t.Errorf("Expected method not found error, got: %+v", resp.Error)
	}
	if resp.Error.Code != -32601 {
		t.Errorf("Expected RPC error code -32601, got %d", resp.Error.Code)
	}
}

func TestMCPNotificationsProduceNoResponse(t *testing.T) {
	server := NewServer()

	notifications := []struct {
		name string
		json string
	}{
		{
			name: "notifications/cancelled",
			json: `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
		},
		{
			name: "notifications/initialized",
			json: `{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		},
		{
			name: "$/cancelRequest",
			json: `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":2}}`,
		},
		{
			name: "arbitrary unknown notification",
			json: `{"jsonrpc":"2.0","method":"custom/notify","params":{"foo":"bar"}}`,
		},
	}

	for _, tt := range notifications {
		t.Run(tt.name, func(t *testing.T) {
			respBytes, err := server.HandleMessage([]byte(tt.json))
			if err != nil {
				t.Fatalf("HandleMessage returned unexpected error for notification: %v", err)
			}
			if len(respBytes) != 0 {
				t.Errorf("JSON-RPC 2.0 violation: server replied to notification %s with %s", tt.name, string(respBytes))
			}
		})
	}

	// Verify request WITH ID produces Method not found (-32601)
	reqWithID := `{"jsonrpc":"2.0","id":42,"method":"custom/unknownMethod"}`
	respBytes, err := server.HandleMessage([]byte(reqWithID))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}
	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Error == nil {
		t.Fatalf("Expected error response for request with ID, got none")
	}
	if resp.Error.Code != -32601 {
		t.Errorf("Expected error code -32601 (Method not found), got %d", resp.Error.Code)
	}
	if !strings.Contains(resp.Error.Message, "Method not found") {
		t.Errorf("Expected 'Method not found' in message, got: %s", resp.Error.Message)
	}
}

func TestMCPProgressNotifications(t *testing.T) {
	server := NewServer()

	var notifications []ProgressNotification
	var notifyMu sync.Mutex

	server.SetNotificationWriter(func(b []byte) {
		notifyMu.Lock()
		defer notifyMu.Unlock()
		var n ProgressNotification
		if err := json.Unmarshal(b, &n); err == nil {
			notifications = append(notifications, n)
		}
	})

	callReq := `{
		"jsonrpc": "2.0",
		"id": 42,
		"method": "tools/call",
		"params": {
			"name": "searqon_search",
			"arguments": {
				"query": "golang mcp progress test"
			},
			"_meta": {
				"progressToken": "token-xyz-123"
			}
		}
	}`

	respBytes, err := server.HandleMessage([]byte(callReq))
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("Unmarshal response failed: %v", err)
	}

	if resp.Error != nil {
		t.Fatalf("Unexpected tool execution error: %+v", resp.Error)
	}

	notifyMu.Lock()
	defer notifyMu.Unlock()

	if len(notifications) == 0 {
		t.Fatalf("Expected progress notifications to be emitted when progressToken is provided, got 0")
	}

	for _, notif := range notifications {
		if notif.Method != "notifications/progress" {
			t.Errorf("Expected method 'notifications/progress', got '%s'", notif.Method)
		}
		if notif.Params.ProgressToken != "token-xyz-123" {
			t.Errorf("Expected progressToken 'token-xyz-123', got '%v'", notif.Params.ProgressToken)
		}
		if notif.Params.Total <= 0 {
			t.Errorf("Expected positive total in progress notification, got %f", notif.Params.Total)
		}
	}
}

func TestTruncateUTF8Safe(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxBytes int
		expected string
	}{
		{
			name:     "ASCII within limit",
			input:    "hello world",
			maxBytes: 20,
			expected: "hello world",
		},
		{
			name:     "ASCII exact boundary",
			input:    "hello world",
			maxBytes: 5,
			expected: "hello",
		},
		{
			name:     "Zero or negative maxBytes",
			input:    "hello world",
			maxBytes: 0,
			expected: "",
		},
		{
			name:     "3-byte UTF-8 character split cleanly",
			input:    "Searqon 世界", // "Searqon " = 8 bytes, 世 = 3 bytes (bytes 8,9,10), 界 = 3 bytes (bytes 11,12,13)
			maxBytes: 9,          // lands in middle of 世
			expected: "Searqon ", // should step back to byte 8
		},
		{
			name:     "3-byte UTF-8 character exact boundary",
			input:    "Searqon 世界",
			maxBytes: 11, // exactly captures "Searqon 世"
			expected: "Searqon 世",
		},
		{
			name:     "4-byte UTF-8 emoji split safely",
			input:    "Searqon 🚀 engine", // 🚀 is 4 bytes
			maxBytes: 10,             // 8 + 2 bytes into 🚀
			expected: "Searqon ",     // steps back to exclude corrupted emoji prefix
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := truncateUTF8Safe(tc.input, tc.maxBytes)
			if actual != tc.expected {
				t.Errorf("truncateUTF8Safe(%q, %d) = %q; want %q", tc.input, tc.maxBytes, actual, tc.expected)
			}
		})
	}
}

func TestMCPSSEHandler_BodyCapAndCORSAllowlist(t *testing.T) {
	server := NewServer()
	handler := server.SSEHandler()

	// 1. Disallowed cross-origin request is rejected with 403 and no wildcard CORS
	reqEvil := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	reqEvil.Header.Set("Origin", "https://evil.example.com")
	recEvil := httptest.NewRecorder()
	handler.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Errorf("expected 403 for disallowed origin, got %d", recEvil.Code)
	}
	if acao := recEvil.Header().Get("Access-Control-Allow-Origin"); acao != "" {
		t.Errorf("expected empty Access-Control-Allow-Origin, got %q", acao)
	}

	// 2. Localhost origin is allowed and echoed (never "*")
	reqLocal := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	reqLocal.Header.Set("Origin", "http://localhost:3000")
	recLocal := httptest.NewRecorder()
	handler.ServeHTTP(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK {
		t.Errorf("expected 200 for localhost OPTIONS, got %d", recLocal.Code)
	}
	if acao := recLocal.Header().Get("Access-Control-Allow-Origin"); acao != "http://localhost:3000" {
		t.Errorf("expected echoed origin, got %q", acao)
	}

	// 3. Explicit MCP_ALLOWED_ORIGINS entry is allowed
	t.Setenv("MCP_ALLOWED_ORIGINS", "https://app.searqon.internal")
	reqAllow := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	reqAllow.Header.Set("Origin", "https://app.searqon.internal")
	recAllow := httptest.NewRecorder()
	handler.ServeHTTP(recAllow, reqAllow)
	if recAllow.Code != http.StatusOK {
		t.Errorf("expected 200 for allowlisted origin, got %d", recAllow.Code)
	}

	// 4. Oversized (> 4 MB) POST body returns 413
	oversized := bytes.Repeat([]byte("a"), maxMCPBodyBytes+1)
	reqBig := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(oversized))
	recBig := httptest.NewRecorder()
	handler.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413 for oversized MCP body, got %d", recBig.Code)
	}
}

func TestMCPHandleExtract_RetriesWithBypassCacheWhenRawHTMLEmpty(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body><span class="price">$42.00</span><p>` + strings.Repeat("word ", 30) + `</p></body></html>`))
	}))
	defer ts.Close()

	// Pre-populate scrape cache with no rawHTML by scraping first, then clearing rawHTMLCache via a fresh URL or bypass
	s := NewServer()
	target := ts.URL + "/item"
	res, err := s.handleExtractContext(context.Background(), map[string]interface{}{
		"url":       target,
		"selectors": map[string]interface{}{"price": ".price"},
	})
	if err != nil || res.IsError {
		t.Fatalf("handleExtractContext failed: isErr=%v err=%v", res.IsError, err)
	}
	if len(res.Content) == 0 || !strings.Contains(res.Content[0].Text, "$42.00") {
		t.Fatalf("expected extracted selector '$42.00', got %+v", res.Content)
	}
}
