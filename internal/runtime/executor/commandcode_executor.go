package executor

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/runtime/executor/helps"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/thinking"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/util"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v7/sdk/translator"
)

const (
	commandCodeGenerateURL    = "https://api.commandcode.ai/alpha/generate"
	commandCodeDefaultVersion = "0.25.7"
	commandCodeDefaultMaxBuf  = 8 << 20
)

// CommandCodeExecutor talks to Command Code /alpha/generate so Go-plan keys work.
// Model discovery still uses the OpenAI-compatible /provider/v1/models catalog.
type CommandCodeExecutor struct {
	*OpenAICompatExecutor
}

func NewCommandCodeExecutor(provider string, cfg *config.Config) *CommandCodeExecutor {
	return &CommandCodeExecutor{OpenAICompatExecutor: NewOpenAICompatExecutor(provider, cfg)}
}

func isCommandCodeProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	return strings.Contains(p, "commandcode") || strings.Contains(p, "command-code")
}

func (e *CommandCodeExecutor) Execute(ctx context.Context, auth *cliproxyauth.Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (resp cliproxyexecutor.Response, err error) {
	stream, errStream := e.ExecuteStream(ctx, auth, req, opts)
	if errStream != nil {
		return cliproxyexecutor.Response{}, errStream
	}
	var assembled []byte
	for chunk := range stream.Chunks {
		if chunk.Err != nil {
			return cliproxyexecutor.Response{}, chunk.Err
		}
		if len(chunk.Payload) > 0 {
			assembled = append(assembled, chunk.Payload...)
		}
	}
	return cliproxyexecutor.Response{Payload: assembled, Headers: stream.Headers}, nil
}

func (e *CommandCodeExecutor) ExecuteStream(ctx context.Context, auth *cliproxyauth.Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
	baseModel := thinking.ParseSuffix(req.Model).ModelName
	reporter := helps.NewExecutorUsageReporter(ctx, e, baseModel, auth)
	var execErr error
	defer reporter.TrackFailure(ctx, &execErr)

	_, apiKey := e.resolveCredentials(auth)
	if strings.TrimSpace(apiKey) == "" {
		execErr = statusErr{code: http.StatusUnauthorized, msg: "missing Command Code API key (user_...)"}
		return nil, execErr
	}

	from := opts.SourceFormat
	responseFormat := cliproxyexecutor.ResponseFormatOrSource(opts)
	to := sdktranslator.FromString("openai")
	originalPayload := req.Payload
	if len(opts.OriginalRequest) > 0 {
		originalPayload = opts.OriginalRequest
	}
	isCompat := helps.APIKeyModelIsCompat(req)
	openaiPayload := helps.TranslateRequestWithAPIKeyModelCompatibility(ctx, opts.Headers, e.cfg, from, to, baseModel, req.Payload, true, isCompat)
	openaiPayload, errThink := helps.ApplyRequestThinking(openaiPayload, req, opts, from.String(), to.String(), e.Identifier())
	if errThink != nil {
		execErr = errThink
		return nil, execErr
	}

	ccBody, errBody := openaiChatToCommandCode(baseModel, openaiPayload)
	if errBody != nil {
		execErr = errBody
		return nil, execErr
	}

	httpReq, errReq := http.NewRequestWithContext(ctx, http.MethodPost, commandCodeGenerateURL, bytes.NewReader(ccBody))
	if errReq != nil {
		execErr = errReq
		return nil, execErr
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("x-cli-environment", "cli")
	httpReq.Header.Set("x-command-code-version", commandCodeVersionFromAuth(auth))
	httpReq.Header.Set("x-session-id", uuid.NewString())
	var attrs map[string]string
	if auth != nil {
		attrs = auth.Attributes
	}
	util.ApplyCustomHeadersFromAttrs(httpReq, attrs, opts.Headers)

	var authID, authLabel, authType, authValue string
	if auth != nil {
		authID = auth.ID
		authLabel = auth.Label
		authType, authValue = auth.AccountInfo()
	}
	helps.RecordAPIRequest(ctx, e.cfg, helps.UpstreamRequestLog{
		URL:       commandCodeGenerateURL,
		Method:    http.MethodPost,
		Headers:   httpReq.Header.Clone(),
		Body:      ccBody,
		Provider:  e.Identifier(),
		AuthID:    authID,
		AuthLabel: authLabel,
		AuthType:  authType,
		AuthValue: authValue,
	})

	httpClient := helps.NewProxyAwareHTTPClient(ctx, e.cfg, auth, 0)
	httpResp, errDo := httpClient.Do(httpReq)
	if errDo != nil {
		helps.RecordAPIResponseError(ctx, e.cfg, errDo)
		execErr = errDo
		return nil, execErr
	}
	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		body, _ := io.ReadAll(httpResp.Body)
		_ = httpResp.Body.Close()
		helps.RecordAPIResponseError(ctx, e.cfg, fmt.Errorf("commandcode %d: %s", httpResp.StatusCode, summarizeBody(body)))
		execErr = statusErr{code: httpResp.StatusCode, msg: summarizeBody(body)}
		return nil, execErr
	}

	out := make(chan cliproxyexecutor.StreamChunk, 16)
	state := newCommandCodeStreamState(baseModel)
	var param any
	go func() {
		defer close(out)
		defer httpResp.Body.Close()
		scanner := bufio.NewScanner(httpResp.Body)
		scanner.Buffer(make([]byte, 64*1024), commandCodeDefaultMaxBuf)
		emittedFinish := false
		for scanner.Scan() {
			chunks := commandCodeEventToOpenAIChunks(scanner.Bytes(), state)
			for _, raw := range chunks {
				sse := append([]byte("data: "), raw...)
				sse = append(sse, '\n', '\n')
				translated := helps.TranslateStreamWithClaudeInputTokens(ctx, to, responseFormat, req.Model, originalPayload, openaiPayload, sse, &param, nil)
				for i := range translated {
					select {
					case out <- cliproxyexecutor.StreamChunk{Payload: translated[i]}:
					case <-ctx.Done():
						return
					}
				}
				if bytes.Contains(raw, []byte(`"finish_reason"`)) && !bytes.Contains(raw, []byte(`"finish_reason":null`)) {
					emittedFinish = true
				}
			}
		}
		if errScan := scanner.Err(); errScan != nil {
			helps.RecordAPIResponseError(ctx, e.cfg, errScan)
			reporter.PublishFailure(ctx, errScan)
			select {
			case out <- cliproxyexecutor.StreamChunk{Err: errScan}:
			case <-ctx.Done():
			}
			return
		}
		if !emittedFinish {
			stop := "stop"
			raw := mustOpenAIChunk(state, map[string]any{}, &stop)
			sse := append([]byte("data: "), raw...)
			sse = append(sse, '\n', '\n')
			translated := helps.TranslateStreamWithClaudeInputTokens(ctx, to, responseFormat, req.Model, originalPayload, openaiPayload, sse, &param, nil)
			for i := range translated {
				select {
				case out <- cliproxyexecutor.StreamChunk{Payload: translated[i]}:
				case <-ctx.Done():
					return
				}
			}
		}
		done := helps.TranslateStreamWithClaudeInputTokens(ctx, to, responseFormat, req.Model, originalPayload, openaiPayload, []byte("data: [DONE]\n\n"), &param, nil)
		for i := range done {
			select {
			case out <- cliproxyexecutor.StreamChunk{Payload: done[i]}:
			case <-ctx.Done():
				return
			}
		}
		reporter.EnsurePublished(ctx)
	}()
	return &cliproxyexecutor.StreamResult{Headers: httpResp.Header.Clone(), Chunks: out}, nil
}

func commandCodeVersionFromAuth(auth *cliproxyauth.Auth) string {
	if auth != nil && auth.Attributes != nil {
		if v := strings.TrimSpace(auth.Attributes["header:x-command-code-version"]); v != "" {
			return v
		}
	}
	return commandCodeDefaultVersion
}

func summarizeBody(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		return s[:400] + "..."
	}
	if s == "" {
		return "empty upstream error"
	}
	return s
}

func (e *CommandCodeExecutor) Refresh(_ context.Context, auth *cliproxyauth.Auth) (*cliproxyauth.Auth, error) {
	return auth, nil
}
