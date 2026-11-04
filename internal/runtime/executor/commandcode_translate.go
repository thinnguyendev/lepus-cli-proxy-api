package executor

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/google/uuid"
)

type commandCodeGenerateRequest struct {
	ThreadID       string            `json:"threadId"`
	Config         commandCodeConfig `json:"config"`
	Memory         string            `json:"memory"`
	Taste          any               `json:"taste"`
	Skills         any               `json:"skills"`
	PermissionMode string            `json:"permissionMode"`
	Params         commandCodeParams `json:"params"`
}

type commandCodeConfig struct {
	WorkingDir    string `json:"workingDir"`
	Date          string `json:"date"`
	Environment   string `json:"environment"`
	Structure     []any  `json:"structure"`
	IsGitRepo     bool   `json:"isGitRepo"`
	CurrentBranch string `json:"currentBranch"`
	MainBranch    string `json:"mainBranch"`
	GitStatus     string `json:"gitStatus"`
	RecentCommits []any  `json:"recentCommits"`
}

type commandCodeParams struct {
	Model       string           `json:"model"`
	System      string           `json:"system,omitempty"`
	Messages    []map[string]any `json:"messages"`
	Tools       []map[string]any `json:"tools,omitempty"`
	MaxTokens   int              `json:"max_tokens"`
	Temperature any              `json:"temperature,omitempty"`
	TopP        any              `json:"top_p,omitempty"`
	Stream      bool             `json:"stream"`
}

func openaiChatToCommandCode(model string, openaiPayload []byte) ([]byte, error) {
	root := ojson.ParseBytes(openaiPayload)
	maxTokens := int(root.Get("max_tokens").Int())
	if maxTokens <= 0 {
		maxTokens = int(root.Get("max_output_tokens").Int())
	}
	if maxTokens <= 0 {
		maxTokens = 32000
	}

	var systemParts []string
	var messages []map[string]any
	for _, msg := range root.Get("messages").Array() {
		role := msg.Get("role").String()
		switch role {
		case "system":
			if t := flattenOpenAIContent(msg.Get("content")); t != "" {
				systemParts = append(systemParts, t)
			}
		case "tool":
			messages = append(messages, map[string]any{
				"role": "tool",
				"content": []map[string]any{{
					"type":       "tool-result",
					"toolCallId": msg.Get("tool_call_id").String(),
					"toolName":   msg.Get("name").String(),
					"output":     map[string]any{"type": "text", "value": flattenOpenAIContent(msg.Get("content"))},
				}},
			})
		case "assistant":
			blocks := make([]map[string]any, 0)
			if t := flattenOpenAIContent(msg.Get("content")); t != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": t})
			}
			for _, tc := range msg.Get("tool_calls").Array() {
				args := tc.Get("function.arguments").Value()
				var input any = map[string]any{}
				if s, ok := args.(string); ok && strings.TrimSpace(s) != "" {
					var parsed any
					if json.Unmarshal([]byte(s), &parsed) == nil {
						input = parsed
					}
				} else if args != nil {
					input = args
				}
				blocks = append(blocks, map[string]any{
					"type":       "tool-call",
					"toolCallId": tc.Get("id").String(),
					"toolName":   tc.Get("function.name").String(),
					"input":      input,
				})
			}
			if len(blocks) == 0 {
				blocks = []map[string]any{{"type": "text", "text": ""}}
			}
			messages = append(messages, map[string]any{"role": "assistant", "content": blocks})
		default:
			messages = append(messages, map[string]any{
				"role":    "user",
				"content": openAIContentBlocks(msg.Get("content")),
			})
		}
	}

	var tools []map[string]any
	for _, tool := range root.Get("tools").Array() {
		if tool.Get("type").String() == "function" && tool.Get("function").Exists() {
			schema := tool.Get("function.parameters").Value()
			if schema == nil {
				schema = map[string]any{"type": "object"}
			}
			tools = append(tools, map[string]any{
				"name":         tool.Get("function.name").String(),
				"description":  tool.Get("function.description").String(),
				"input_schema": schema,
			})
			continue
		}
		if tool.Get("name").String() != "" {
			schema := tool.Get("input_schema").Value()
			if schema == nil {
				schema = tool.Get("parameters").Value()
			}
			if schema == nil {
				schema = map[string]any{"type": "object"}
			}
			tools = append(tools, map[string]any{
				"name":         tool.Get("name").String(),
				"description":  tool.Get("description").String(),
				"input_schema": schema,
			})
		}
	}

	params := commandCodeParams{
		Model:     model,
		Messages:  messages,
		MaxTokens: maxTokens,
		Stream:    true,
	}
	if sys := strings.Join(systemParts, "\n\n"); sys != "" {
		params.System = sys
	}
	if len(tools) > 0 {
		params.Tools = tools
	}
	if root.Get("temperature").Exists() {
		params.Temperature = root.Get("temperature").Value()
	}
	if root.Get("top_p").Exists() {
		params.TopP = root.Get("top_p").Value()
	}

	out := commandCodeGenerateRequest{
		ThreadID: uuid.NewString(),
		Config: commandCodeConfig{
			WorkingDir:    "/",
			Date:          time.Now().UTC().Format("2006-01-02"),
			Environment:   runtime.GOOS,
			Structure:     []any{},
			IsGitRepo:     false,
			CurrentBranch: "",
			MainBranch:    "",
			GitStatus:     "",
			RecentCommits: []any{},
		},
		Memory:         "",
		Taste:          nil,
		Skills:         nil,
		PermissionMode: "standard",
		Params:         params,
	}
	payload, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("commandcode: marshal request: %w", err)
	}
	return payload, nil
}

func flattenOpenAIContent(content ojson.Result) string {
	if !content.Exists() || content.Type == ojson.Null {
		return ""
	}
	if content.Type == ojson.String {
		return content.String()
	}
	if content.IsArray() {
		var parts []string
		for _, p := range content.Array() {
			if p.Type == ojson.String {
				parts = append(parts, p.String())
				continue
			}
			if t := p.Get("text").String(); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n")
	}
	return content.String()
}

func openAIContentBlocks(content ojson.Result) []map[string]any {
	if content.Type == ojson.String {
		return []map[string]any{{"type": "text", "text": content.String()}}
	}
	if content.IsArray() {
		var blocks []map[string]any
		for _, p := range content.Array() {
			if p.Type == ojson.String {
				blocks = append(blocks, map[string]any{"type": "text", "text": p.String()})
				continue
			}
			typ := p.Get("type").String()
			if typ == "text" || p.Get("text").Exists() {
				blocks = append(blocks, map[string]any{"type": "text", "text": p.Get("text").String()})
				continue
			}
			if typ == "image_url" || typ == "image" {
				blocks = append(blocks, map[string]any{"type": "text", "text": "[image omitted]"})
			}
		}
		if len(blocks) > 0 {
			return blocks
		}
	}
	return []map[string]any{{"type": "text", "text": ""}}
}

type commandCodeStreamState struct {
	responseID string
	created    int64
	model      string
	chunkIndex int
	toolIndex  int
	toolByID   map[string]int
	usage      map[string]any
	finish     string
}

func newCommandCodeStreamState(model string) *commandCodeStreamState {
	return &commandCodeStreamState{
		responseID: "chatcmpl-" + uuid.NewString(),
		created:    time.Now().Unix(),
		model:      model,
		toolByID:   map[string]int{},
	}
}

func commandCodeEventToOpenAIChunks(line []byte, state *commandCodeStreamState) [][]byte {
	trimmed := strings.TrimSpace(string(line))
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "data:") {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
	}
	if trimmed == "" || trimmed == "[DONE]" {
		return nil
	}
	event := ojson.Parse(trimmed)
	if !event.Exists() || event.Get("type").String() == "" {
		return nil
	}
	typ := event.Get("type").String()
	var out [][]byte
	switch typ {
	case "text-delta":
		text := event.Get("text").String()
		if text == "" {
			text = event.Get("delta").String()
		}
		if text == "" {
			return nil
		}
		delta := map[string]any{"content": text}
		if state.chunkIndex == 0 {
			delta["role"] = "assistant"
		}
		state.chunkIndex++
		out = append(out, mustOpenAIChunk(state, delta, nil))
	case "reasoning-delta":
		text := event.Get("text").String()
		if text == "" {
			return nil
		}
		delta := map[string]any{"reasoning_content": text}
		if state.chunkIndex == 0 {
			delta["role"] = "assistant"
		}
		state.chunkIndex++
		out = append(out, mustOpenAIChunk(state, delta, nil))
	case "tool-input-start":
		id := commandCodeFirstNonEmpty(event.Get("id").String(), event.Get("toolCallId").String())
		if id == "" {
			id = fmt.Sprintf("call_%d", state.toolIndex)
		}
		idx, ok := state.toolByID[id]
		if !ok {
			idx = state.toolIndex
			state.toolByID[id] = idx
			state.toolIndex++
		}
		delta := map[string]any{
			"tool_calls": []map[string]any{{
				"index": idx,
				"id":    id,
				"type":  "function",
				"function": map[string]any{
					"name":      event.Get("toolName").String(),
					"arguments": "",
				},
			}},
		}
		if state.chunkIndex == 0 {
			delta["role"] = "assistant"
		}
		state.chunkIndex++
		out = append(out, mustOpenAIChunk(state, delta, nil))
	case "tool-input-delta":
		id := commandCodeFirstNonEmpty(event.Get("id").String(), event.Get("toolCallId").String())
		idx, ok := state.toolByID[id]
		if !ok {
			return nil
		}
		out = append(out, mustOpenAIChunk(state, map[string]any{
			"tool_calls": []map[string]any{{
				"index": idx,
				"function": map[string]any{
					"arguments": event.Get("delta").String(),
				},
			}},
		}, nil))
	case "tool-call":
		id := event.Get("toolCallId").String()
		if id == "" || mapHas(state.toolByID, id) {
			return nil
		}
		idx := state.toolIndex
		state.toolByID[id] = idx
		state.toolIndex++
		args := event.Get("input").Raw
		if args == "" {
			args = "{}"
		}
		delta := map[string]any{
			"tool_calls": []map[string]any{{
				"index": idx,
				"id":    id,
				"type":  "function",
				"function": map[string]any{
					"name":      event.Get("toolName").String(),
					"arguments": args,
				},
			}},
		}
		if state.chunkIndex == 0 {
			delta["role"] = "assistant"
		}
		state.chunkIndex++
		out = append(out, mustOpenAIChunk(state, delta, nil))
	case "finish-step":
		state.finish = mapCommandCodeFinish(event.Get("finishReason").String())
		if event.Get("usage").Exists() {
			state.usage = openAIUsageFromCommandCode(event.Get("usage"))
		}
	case "finish":
		reason := state.finish
		if reason == "" {
			reason = mapCommandCodeFinish(event.Get("finishReason").String())
		}
		if reason == "" {
			reason = "stop"
		}
		chunk := mustOpenAIChunk(state, map[string]any{}, &reason)
		if event.Get("totalUsage").Exists() {
			state.usage = openAIUsageFromCommandCode(event.Get("totalUsage"))
		}
		if state.usage != nil {
			var obj map[string]any
			_ = json.Unmarshal(chunk, &obj)
			obj["usage"] = state.usage
			chunk, _ = json.Marshal(obj)
		}
		out = append(out, chunk)
	case "error":
		errVal := event.Get("error").String()
		if errVal == "" {
			errVal = event.Get("message").String()
		}
		if errVal == "" {
			errVal = "commandcode error"
		}
		stop := "stop"
		if state.chunkIndex == 0 {
			out = append(out, mustOpenAIChunk(state, map[string]any{"role": "assistant", "content": "[Command Code error: " + errVal + "]"}, nil))
		} else {
			out = append(out, mustOpenAIChunk(state, map[string]any{"content": "\n\n[Command Code error: " + errVal + "]"}, nil))
		}
		out = append(out, mustOpenAIChunk(state, map[string]any{}, &stop))
	}
	return out
}

func mapHas(m map[string]int, key string) bool {
	_, ok := m[key]
	return ok
}

func commandCodeFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func mapCommandCodeFinish(reason string) string {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "tool-calls", "tool_calls":
		return "tool_calls"
	case "length":
		return "length"
	default:
		if reason == "" {
			return ""
		}
		return "stop"
	}
}

func openAIUsageFromCommandCode(usage ojson.Result) map[string]any {
	in := usage.Get("inputTokens").Int()
	out := usage.Get("outputTokens").Int()
	total := usage.Get("totalTokens").Int()
	if total == 0 {
		total = in + out
	}
	return map[string]any{
		"prompt_tokens":     in,
		"completion_tokens": out,
		"total_tokens":      total,
	}
}

func mustOpenAIChunk(state *commandCodeStreamState, delta map[string]any, finish *string) []byte {
	obj := map[string]any{
		"id":      state.responseID,
		"object":  "chat.completion.chunk",
		"created": state.created,
		"model":   state.model,
		"choices": []map[string]any{{
			"index":         0,
			"delta":         delta,
			"finish_reason": finish,
		}},
	}
	raw, _ := json.Marshal(obj)
	return raw
}
