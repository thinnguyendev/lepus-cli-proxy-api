package usagestats

import (
	"context"
	"net/http"
	"testing"

	internallogging "github.com/router-for-me/CLIProxyAPI/v8/internal/logging"
	coreusage "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
)

func resetState(t *testing.T) {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	requests = 0
	successes = 0
	failures = 0
	tokens = tokenTotals{}
	modalities = map[string]*bucketStats{
		modalityText:  {},
		modalityImage: {},
	}
	modelStats = make(map[string]*modelStat)
}

func statusCtx(status int) context.Context {
	ctx := internallogging.WithResponseStatusHolder(context.Background())
	internallogging.SetResponseStatus(ctx, status)
	return ctx
}

func TestPluginAggregatesTokensAndModalities(t *testing.T) {
	resetState(t)
	plugin := &plugin{}

	imageCount := int64(1)
	plugin.HandleUsage(internallogging.WithEndpoint(statusCtx(http.StatusOK), "POST /v1/images/generations"), coreusage.Record{
		Provider: "openai",
		Model:    "gpt-image-2.5",
		Detail: coreusage.Detail{
			InputTokens:  100,
			OutputTokens: 0,
			TotalTokens:  100,
			ImageCount:   &imageCount,
		},
	})
	plugin.HandleUsage(internallogging.WithEndpoint(statusCtx(http.StatusOK), "POST /v1/chat/completions"), coreusage.Record{
		Provider: "codex",
		Model:    "gpt-5.6-sol",
		Detail: coreusage.Detail{
			InputTokens:     1000,
			OutputTokens:    500,
			ReasoningTokens: 200,
			CachedTokens:    300,
			TotalTokens:     2000,
		},
	})
	plugin.HandleUsage(internallogging.WithEndpoint(statusCtx(http.StatusBadGateway), "POST /v1/chat/completions"), coreusage.Record{
		Provider: "codex",
		Model:    "gpt-5.6-sol",
		Failed:   true,
		Detail:   coreusage.Detail{TotalTokens: 50},
	})

	snap := Current()
	if !snap.Enabled {
		t.Fatal("expected enabled snapshot")
	}
	if snap.Requests != 3 || snap.Success != 2 || snap.Failed != 1 {
		t.Fatalf("unexpected request totals: %+v", snap)
	}
	if snap.Tokens.Total != 2150 || snap.Tokens.Input != 1100 || snap.Tokens.Output != 500 || snap.Tokens.Reasoning != 200 || snap.Tokens.Cached != 300 {
		t.Fatalf("unexpected token totals: %+v", snap.Tokens)
	}

	image := snap.Modalities[modalityImage]
	if image.Requests != 1 || image.Tokens.Total != 100 {
		t.Fatalf("unexpected image modality: %+v", image)
	}
	text := snap.Modalities[modalityText]
	if text.Requests != 2 || text.Success != 1 || text.Failed != 1 || text.Tokens.Total != 2050 {
		t.Fatalf("unexpected text modality: %+v", text)
	}

	if len(snap.Models) != 2 {
		t.Fatalf("expected 2 model entries, got %d", len(snap.Models))
	}
	if snap.Models[0].Name != "gpt-5.6-sol" || snap.Models[0].Requests != 2 || snap.Models[0].Tokens != 2050 {
		t.Fatalf("unexpected top model: %+v", snap.Models[0])
	}
}

func TestModalityForFallsBackToModelName(t *testing.T) {
	resetState(t)
	record := coreusage.Record{Model: "gemini-2.5-flash-image"}
	if got := modalityFor(context.Background(), record); got != modalityImage {
		t.Fatalf("expected image modality for image model name, got %q", got)
	}
	record = coreusage.Record{Model: "gpt-5.6-sol"}
	if got := modalityFor(context.Background(), record); got != modalityText {
		t.Fatalf("expected text modality, got %q", got)
	}
}
