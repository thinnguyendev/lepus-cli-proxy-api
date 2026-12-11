package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/gin-gonic/gin"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func newMCPServer(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	s := &Server{cfg: &config.Config{Port: 1}, engine: gin.New()}
	s.engine.POST("/mcp", s.handleMCP)
	s.engine.GET("/mcp", s.serveMCPDocs)
	return s.engine
}

func mcpPost(t *testing.T, engine *gin.Engine, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	out := make(map[string]any)
	if recorder.Body.Len() > 0 {
		if errDecode := json.Unmarshal(recorder.Body.Bytes(), &out); errDecode != nil {
			t.Fatalf("response is not valid JSON: %v (%q)", errDecode, recorder.Body.String())
		}
	}
	return recorder.Code, out
}

func rpcErr(t *testing.T, out map[string]any) int {
	t.Helper()
	errObj, ok := out["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got %v", out)
	}
	code, _ := errObj["code"].(float64)
	return int(code)
}

func TestMCPInitialize(t *testing.T) {
	engine := newMCPServer(t)
	status, out := mcpPost(t, engine, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	result, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result: %v", out)
	}
	if result["protocolVersion"] != mcpProtocolVersion {
		t.Fatalf("protocolVersion = %v", result["protocolVersion"])
	}
	serverInfo, ok := result["serverInfo"].(map[string]any)
	if !ok || serverInfo["name"] != mcpServerName {
		t.Fatalf("serverInfo = %v", result["serverInfo"])
	}
}

func TestMCPPingAndToolsList(t *testing.T) {
	engine := newMCPServer(t)

	_, out := mcpPost(t, engine, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if _, ok := out["result"].(map[string]any); !ok {
		t.Fatalf("ping result = %v", out)
	}

	_, out = mcpPost(t, engine, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	result, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/list result = %v", out)
	}
	tools, ok := result["tools"].([]any)
	if !ok || len(tools) != 3 {
		t.Fatalf("tools = %v", result["tools"])
	}
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		entry, _ := tool.(map[string]any)
		name, _ := entry["name"].(string)
		names = append(names, name)
		if _, okSchema := entry["inputSchema"].(map[string]any); !okSchema {
			t.Fatalf("tool %s missing inputSchema", name)
		}
	}
	joined := strings.Join(names, ",")
	for _, want := range []string{"list_image_models", "generate_image", "edit_image"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing tool %s in %s", want, joined)
		}
	}
}

func TestMCPNotificationAccepted(t *testing.T) {
	engine := newMCPServer(t)
	status, out := mcpPost(t, engine, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if status != http.StatusAccepted {
		t.Fatalf("status = %d", status)
	}
	if len(out) != 0 {
		t.Fatalf("notification must not produce a body, got %v", out)
	}
}

func TestMCPProtocolErrors(t *testing.T) {
	engine := newMCPServer(t)

	cases := []struct {
		name string
		body string
		code int
	}{
		{"invalid json", `{not-json`, -32700},
		{"batch unsupported", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, -32600},
		{"missing method", `{"jsonrpc":"2.0","id":1}`, -32600},
		{"wrong jsonrpc version", `{"jsonrpc":"1.0","id":1,"method":"ping"}`, -32600},
		{"unknown method", `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`, -32601},
		{"unknown tool", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope","arguments":{}}}`, -32602},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, out := mcpPost(t, engine, tc.body)
			if status != http.StatusOK {
				t.Fatalf("status = %d", status)
			}
			if code := rpcErr(t, out); code != tc.code {
				t.Fatalf("error code = %d, want %d", code, tc.code)
			}
		})
	}
}

func TestMCPGenerateImageValidatesPrompt(t *testing.T) {
	engine := newMCPServer(t)
	_, out := mcpPost(t, engine, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"generate_image","arguments":{"prompt":"  "}}}`)
	result, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("result = %v", out)
	}
	if result["isError"] != true {
		t.Fatalf("expected isError=true, got %v", result)
	}
}

func TestMCPEditImageRequiresImages(t *testing.T) {
	engine := newMCPServer(t)
	_, out := mcpPost(t, engine, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"edit_image","arguments":{"prompt":"make it blue"}}}`)
	result, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("result = %v", out)
	}
	if result["isError"] != true {
		t.Fatalf("expected isError=true, got %v", result)
	}
}

func TestMCPDocsEndpoint(t *testing.T) {
	engine := newMCPServer(t)
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	req.Host = "example.test"
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if ct := recorder.Header().Get("Content-Type"); !strings.Contains(ct, "text/markdown") {
		t.Fatalf("content-type = %s", ct)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "http://example.test/mcp") {
		t.Fatalf("docs should substitute base URL, got %.200s", body)
	}
	for _, want := range []string{"generate_image", "edit_image", "list_image_models", "Authorization: Bearer"} {
		if !strings.Contains(body, want) {
			t.Fatalf("docs missing %q", want)
		}
	}
}
