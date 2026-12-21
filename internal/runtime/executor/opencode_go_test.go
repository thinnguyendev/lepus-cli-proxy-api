package executor

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	ex "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	tr "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestOpenCodeGoInference(t *testing.T) {
	e := NewOpenAICompatExecutor("opencode-go", &config.Config{})
	a := &coreauth.Auth{Provider: "opencode-go", Metadata: map[string]any{"access_token": "test-token"}}
	for _, tc := range []struct {
		model, path    string
		format         tr.Format
		payload, reply string
	}{
		{"glm-5.3", "openai/v1/chat/completions", tr.FormatOpenAI, `{"messages":[{"role":"user","content":"hi"}]}`, `{"choices":[{"message":{"content":"ok"}}]}`},
		{"gpt-6-luna", "openai/v1/responses", tr.FormatOpenAIResponse, `{"input":"hi"}`, `{"output":[]}`},
		{"minimax-m3", "anthropic/v1/messages", tr.FormatClaude, `{"messages":[{"role":"user","content":"hi"}],"max_tokens":100}`, `{"content":[]}`},
	} {
		t.Run(tc.model, func(t *testing.T) {
			calls := 0
			ctx := context.WithValue(context.Background(), "cliproxy.roundtripper", openAICompatTTFTRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				raw, _ := io.ReadAll(r.Body)
				if r.Header.Get("X-OpenCode-Session") == "" || r.URL.String() != "https://opencode.ai/inference/go/"+tc.path || r.Header.Get("Authorization") != "Bearer test-token" || ojson.GetBytes(raw, "model").String() != tc.model {
					t.Fatalf("incorrect request %s %s", r.URL, raw)
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.reply))}, nil
			}))
			_, err := e.Execute(ctx, a, ex.Request{Model: "opencode-go/" + tc.model, Payload: []byte(tc.payload)}, ex.Options{SourceFormat: tc.format})
			if err != nil || calls != 1 {
				t.Fatal(err, calls)
			}
		})
	}
}

func TestOpenCodeGoStream(t *testing.T) {
	e := NewOpenAICompatExecutor("opencode-go", &config.Config{})
	a := &coreauth.Auth{Provider: "opencode-go", Metadata: map[string]any{"access_token": "test-token"}}
	ctx := context.WithValue(context.Background(), "cliproxy.roundtripper", openAICompatTTFTRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		if r.Header.Get("X-OpenCode-Session") != "ses_test" || r.URL.Path != "/inference/go/openai/v1/chat/completions" || ojson.GetBytes(raw, "model").String() != "glm-5.3" {
			t.Fatal("unexpected stream route")
		}
		data := "data: " + `{"choices":[{"delta":{"content":"hello"},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
	}))
	headers := http.Header{}
	headers.Set("X-OpenCode-Session", "ses_test")
	result, err := e.ExecuteStream(ctx, a, ex.Request{Model: "opencode-go/glm-5.3", Payload: []byte(`{"messages":[{"role":"user","content":"hi"}],"stream":true}`)}, ex.Options{Stream: true, SourceFormat: tr.FormatOpenAI, Headers: headers})
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	for chunk := range result.Chunks {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		output.Write(chunk.Payload)
	}
	if !strings.Contains(output.String(), "hello") {
		t.Fatal("missing text")
	}
}
