package auth

import (
	"context"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func TestModelAccessBlocksAllExecutionModes(t *testing.T) {
	m := NewManager(nil, nil, nil)
	t.Cleanup(func() { registry.GetGlobalRegistry().SetModelAccess(config.ModelAccessConfig{}) })
	m.SetConfig(&config.Config{ModelAccess: config.ModelAccessConfig{DisabledModels: []string{"denied"}, DisabledProviders: []string{"blocked"}}})
	for _, tc := range []struct{ model, provider string }{{"denied(high)", "enabled"}, {"anything", "blocked"}} {
		req := executor.Request{Model: tc.model}
		_, err := m.Execute(context.Background(), []string{tc.provider}, req, executor.Options{})
		if e, ok := err.(*Error); !ok || e.StatusCode() != 403 {
			t.Fatalf("Execute: %v", err)
		}
		_, err = m.ExecuteCount(context.Background(), []string{tc.provider}, req, executor.Options{})
		if e, ok := err.(*Error); !ok || e.StatusCode() != 403 {
			t.Fatalf("Count: %v", err)
		}
		_, err = m.ExecuteStream(context.Background(), []string{tc.provider}, req, executor.Options{})
		if e, ok := err.(*Error); !ok || e.StatusCode() != 403 {
			t.Fatalf("Stream: %v", err)
		}
	}
	if err := m.checkModelAccess("allowed", []string{"enabled", "blocked"}); err != nil {
		t.Fatal(err)
	}
	_, _, err := applyRequestAfterAuthInterceptor(context.Background(), nil, "enabled", executor.Request{Model: "denied"}, executor.Options{}, "alias")
	if err == nil {
		t.Fatal("translated upstream model bypassed access control")
	}
}
