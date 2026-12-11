package api

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/regexp"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/buildinfo"
)

const (
	mcpProtocolVersion = "2025-06-18"
	mcpServerName      = "cliproxyapi-image-studio"
	mcpMaxBodyBytes    = 4 << 20
)

var mcpImageModelPattern = regexp.MustCompile(`(?i)(image|imagen|dall-?e|flux|seedream|seededit|stable[-\s]?diffusion|sdxl|banana|ideogram|recraft|kolors|cogview|wanx)`)

var mcpHTTPClient = &http.Client{}

// mcpTools is the static catalog exposed via tools/list.
var mcpTools = []gin.H{
	{
		"name":        "list_image_models",
		"description": "List image-generation models available to your account on this server, including model ids to pass to generate_image/edit_image.",
		"inputSchema": gin.H{
			"type":       "object",
			"properties": gin.H{},
		},
	},
	{
		"name":        "generate_image",
		"description": "Generate one or more images from a text prompt using an image model hosted by this proxy.",
		"inputSchema": gin.H{
			"type": "object",
			"properties": gin.H{
				"prompt":  gin.H{"type": "string", "description": "Text description of the desired image."},
				"model":   gin.H{"type": "string", "description": "Image model id (see list_image_models). Optional; the server default is used when omitted."},
				"size":    gin.H{"type": "string", "description": "Image size, e.g. \"1024x1024\", \"1024x1536\", \"1536x1024\". Optional."},
				"quality": gin.H{"type": "string", "description": "Rendering quality, e.g. \"low\", \"medium\", \"high\", \"auto\". Optional."},
				"n":       gin.H{"type": "integer", "description": "Number of images to generate (1-4). Default 1.", "minimum": 1, "maximum": 4},
			},
			"required": []string{"prompt"},
		},
	},
	{
		"name":        "edit_image",
		"description": "Edit or transform existing images guided by a text prompt (inpainting, restyling, combining references).",
		"inputSchema": gin.H{
			"type": "object",
			"properties": gin.H{
				"prompt": gin.H{"type": "string", "description": "Text description of the edit to apply."},
				"images": gin.H{
					"type":        "array",
					"items":       gin.H{"type": "string"},
					"description": "Source images as base64 payloads or data URLs (data:image/png;base64,...).",
				},
				"model":   gin.H{"type": "string", "description": "Image model id (see list_image_models). Optional."},
				"size":    gin.H{"type": "string", "description": "Output size, e.g. \"1024x1024\". Optional."},
				"quality": gin.H{"type": "string", "description": "Rendering quality. Optional."},
				"n":       gin.H{"type": "integer", "description": "Number of edited images (1-4). Default 1.", "minimum": 1, "maximum": 4},
			},
			"required": []string{"prompt", "images"},
		},
	},
}

type mcpEnvelope struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      any            `json:"id"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

func mcpJSONRPCError(id any, code int, message string) gin.H {
	return gin.H{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   gin.H{"code": code, "message": message},
	}
}

func mcpJSONRPCResult(id any, result any) gin.H {
	return gin.H{"jsonrpc": "2.0", "id": id, "result": result}
}

// registerMCPRoutes wires the MCP endpoint: POST /mcp is authenticated with the
// same access manager as /v1 (per-account user keys), GET /mcp serves public docs.
func (s *Server) registerMCPRoutes() {
	mcp := s.engine.Group("/mcp")
	mcp.Use(AuthMiddleware(s.accessManager))
	mcp.POST("", s.handleMCP)
	s.engine.GET("/mcp", s.serveMCPDocs)
}

func (s *Server) handleMCP(c *gin.Context) {
	body, errRead := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, mcpMaxBodyBytes))
	if errRead != nil {
		c.JSON(http.StatusOK, mcpJSONRPCError(nil, -32700, "failed to read request body"))
		return
	}
	if !json.Valid(body) {
		c.JSON(http.StatusOK, mcpJSONRPCError(nil, -32700, "parse error: body must be valid JSON"))
		return
	}
	if len(body) > 0 && body[0] == '[' {
		c.JSON(http.StatusOK, mcpJSONRPCError(nil, -32600, "invalid request: JSON-RPC batching is not supported"))
		return
	}

	var msg mcpEnvelope
	if errDecode := json.Unmarshal(body, &msg); errDecode != nil {
		c.JSON(http.StatusOK, mcpJSONRPCError(nil, -32700, fmt.Sprintf("parse error: %v", errDecode)))
		return
	}
	if msg.JSONRPC != "2.0" || strings.TrimSpace(msg.Method) == "" {
		c.JSON(http.StatusOK, mcpJSONRPCError(msg.ID, -32600, "invalid request: expected jsonrpc 2.0 message with a method"))
		return
	}

	// Notifications carry no id and must not receive a response body.
	if msg.ID == nil {
		c.Status(http.StatusAccepted)
		return
	}

	switch msg.Method {
	case "initialize":
		c.JSON(http.StatusOK, mcpJSONRPCResult(msg.ID, gin.H{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    gin.H{"tools": gin.H{"listChanged": false}},
			"serverInfo":      gin.H{"name": mcpServerName, "version": buildinfo.Version},
			"instructions":    "Image generation tools backed by this CLIProxyAPI deployment. Call list_image_models to discover available image models, then generate_image with a prompt (optionally model/size/quality) or edit_image with source images. Access and provider/model limits follow the account tied to the bearer token used for this MCP connection.",
		}))
	case "ping":
		c.JSON(http.StatusOK, mcpJSONRPCResult(msg.ID, gin.H{}))
	case "tools/list":
		c.JSON(http.StatusOK, mcpJSONRPCResult(msg.ID, gin.H{"tools": mcpTools}))
	case "tools/call":
		s.handleMCPToolCall(c, msg)
	default:
		c.JSON(http.StatusOK, mcpJSONRPCError(msg.ID, -32601, fmt.Sprintf("method not found: %s", msg.Method)))
	}
}

func (s *Server) handleMCPToolCall(c *gin.Context, msg mcpEnvelope) {
	name, _ := msg.Params["name"].(string)
	args, _ := msg.Params["arguments"].(map[string]any)

	var result gin.H
	switch name {
	case "list_image_models":
		result = s.mcpListImageModels(c)
	case "generate_image":
		result = s.mcpImageTool(c, "/v1/images/generations", args, false)
	case "edit_image":
		result = s.mcpImageTool(c, "/v1/images/edits", args, true)
	default:
		c.JSON(http.StatusOK, mcpJSONRPCError(msg.ID, -32602, fmt.Sprintf("unknown tool: %s", name)))
		return
	}
	c.JSON(http.StatusOK, mcpJSONRPCResult(msg.ID, result))
}

func mcpTextContent(text string) gin.H {
	return gin.H{"type": "text", "text": text}
}

func mcpToolError(text string) gin.H {
	return gin.H{"content": []gin.H{mcpTextContent(text)}, "isError": true}
}

// mcpLoopback forwards the caller's credential to the local /v1 API so that
// authentication, per-account access policies, routing, and usage accounting
// behave exactly as a direct API call.
func (s *Server) mcpLoopback(c *gin.Context, method, path string, body []byte) (int, []byte, error) {
	cfg := s.getConfig()
	if cfg == nil || cfg.Port <= 0 {
		return 0, nil, fmt.Errorf("server port unavailable")
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, errReq := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", cfg.Port, path), reader)
	if errReq != nil {
		return 0, nil, errReq
	}
	if auth := strings.TrimSpace(c.GetHeader("Authorization")); auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, errDo := mcpHTTPClient.Do(req)
	if errDo != nil {
		return 0, nil, errDo
	}
	defer func() {
		if errClose := resp.Body.Close(); errClose != nil {
			log.Errorf("mcp loopback: close body: %v", errClose)
		}
	}()
	respBody, errRead := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if errRead != nil {
		return resp.StatusCode, nil, errRead
	}
	return resp.StatusCode, respBody, nil
}

func (s *Server) mcpListImageModels(c *gin.Context) gin.H {
	status, body, err := s.mcpLoopback(c, http.MethodGet, "/v1/models", nil)
	if err != nil {
		return mcpToolError(fmt.Sprintf("failed to list models: %v", err))
	}
	if status != http.StatusOK {
		return mcpToolError(fmt.Sprintf("model listing failed with status %d: %s", status, truncateMCPBody(body)))
	}

	type modelEntry struct {
		ID string `json:"id"`
	}
	var payload struct {
		Data   []modelEntry `json:"data"`
		Models []modelEntry `json:"models"`
	}
	if errDecode := json.Unmarshal(body, &payload); errDecode != nil {
		return mcpToolError(fmt.Sprintf("failed to parse model list: %v", errDecode))
	}
	entries := payload.Data
	if len(entries) == 0 {
		entries = payload.Models
	}
	imageModels := make([]string, 0, len(entries))
	for _, entry := range entries {
		if mcpImageModelPattern.MatchString(entry.ID) {
			imageModels = append(imageModels, entry.ID)
		}
	}
	out, errMarshal := json.Marshal(gin.H{"image_models": imageModels, "count": len(imageModels)})
	if errMarshal != nil {
		return mcpToolError(fmt.Sprintf("failed to encode model list: %v", errMarshal))
	}
	return gin.H{
		"content": []gin.H{mcpTextContent(string(out))},
		"structuredContent": gin.H{
			"image_models": imageModels,
			"count":        len(imageModels),
		},
	}
}

// mcpImageTool proxies generate/edit calls to the images API and converts the
// response into MCP content blocks (inline images plus a text summary).
func (s *Server) mcpImageTool(c *gin.Context, path string, args map[string]any, edit bool) gin.H {
	prompt, _ := args["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		return mcpToolError("invalid arguments: prompt is required")
	}

	payload := gin.H{"prompt": prompt, "response_format": "b64_json"}
	if v, ok := args["model"].(string); ok && strings.TrimSpace(v) != "" {
		payload["model"] = strings.TrimSpace(v)
	}
	if v, ok := args["size"].(string); ok && strings.TrimSpace(v) != "" {
		payload["size"] = strings.TrimSpace(v)
	}
	if v, ok := args["quality"].(string); ok && strings.TrimSpace(v) != "" {
		payload["quality"] = strings.TrimSpace(v)
	}
	switch v := args["n"].(type) {
	case float64:
		if v >= 1 && v <= 4 {
			payload["n"] = int64(v)
		}
	case int64:
		if v >= 1 && v <= 4 {
			payload["n"] = v
		}
	}
	if edit {
		images, ok := args["images"].([]any)
		if !ok || len(images) == 0 {
			return mcpToolError("invalid arguments: images must be a non-empty array of base64 payloads or data URLs")
		}
		normalized := make([]string, 0, len(images))
		for _, item := range images {
			if str, okStr := item.(string); okStr && strings.TrimSpace(str) != "" {
				normalized = append(normalized, str)
			}
		}
		if len(normalized) == 0 {
			return mcpToolError("invalid arguments: images must contain at least one non-empty string")
		}
		payload["image"] = normalized
	}

	body, errMarshal := json.Marshal(payload)
	if errMarshal != nil {
		return mcpToolError(fmt.Sprintf("failed to encode request: %v", errMarshal))
	}
	status, respBody, err := s.mcpLoopback(c, http.MethodPost, path, body)
	if err != nil {
		return mcpToolError(fmt.Sprintf("image request failed: %v", err))
	}
	if status != http.StatusOK {
		return mcpToolError(fmt.Sprintf("image request failed with status %d: %s", status, truncateMCPBody(respBody)))
	}

	type imageItem struct {
		B64JSON string `json:"b64_json"`
		URL     string `json:"url"`
	}
	var parsed struct {
		Data []imageItem `json:"data"`
	}
	if errDecode := json.Unmarshal(respBody, &parsed); errDecode != nil {
		return mcpToolError(fmt.Sprintf("failed to parse image response: %v", errDecode))
	}
	if len(parsed.Data) == 0 {
		return mcpToolError("image request returned no images")
	}

	content := make([]gin.H, 0, len(parsed.Data)+1)
	links := make([]string, 0, len(parsed.Data))
	inline := 0
	for _, item := range parsed.Data {
		if item.B64JSON != "" {
			content = append(content, gin.H{"type": "image", "data": item.B64JSON, "mimeType": "image/png"})
			inline++
		} else if item.URL != "" {
			links = append(links, item.URL)
		}
	}
	summary := fmt.Sprintf("Generated %d image(s) via %s.", len(parsed.Data), strings.TrimPrefix(path, "/v1/images/"))
	if len(links) > 0 {
		summary += "\nImage URLs:\n" + strings.Join(links, "\n")
	}
	content = append([]gin.H{mcpTextContent(summary)}, content...)
	return gin.H{"content": content, "isError": false}
}

func truncateMCPBody(body []byte) string {
	const limit = 512
	text := strings.TrimSpace(string(body))
	if len(text) > limit {
		return text[:limit] + "..."
	}
	return text
}

//go:embed mcp_docs.md
var mcpDocsMarkdown string

// serveMCPDocs returns the public, agent-readable documentation for the MCP endpoint.
func (s *Server) serveMCPDocs(c *gin.Context) {
	base := fmt.Sprintf("%s://%s", mcpRequestScheme(c), c.Request.Host)
	c.Data(http.StatusOK, "text/markdown; charset=utf-8", []byte(strings.ReplaceAll(mcpDocsMarkdown, "{base}", base)))
}

func mcpRequestScheme(c *gin.Context) string {
	if proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); proto != "" {
		return proto
	}
	if c.Request.TLS != nil {
		return "https"
	}
	return "http"
}
