package auth

import (
	"context"
	"testing"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func TestBatchRotationUsesEveryAccountAndSkipsExcluded(t *testing.T) {
	s := &BatchRoundRobinSelector{BatchSize: 3}
	accounts := []*Auth{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
	for i := 0; i < 30; i++ {
		picked, err := s.Pick(context.Background(), "test", "model", cliproxyexecutor.Options{}, accounts)
		if err != nil || picked.ID != accounts[(i/3)%len(accounts)].ID {
			t.Fatalf("pick %d: %v %v", i, picked, err)
		}
	}
	s = &BatchRoundRobinSelector{BatchSize: 3}
	_, _ = s.Pick(context.Background(), "test", "model", cliproxyexecutor.Options{}, accounts)
	picked, err := s.Pick(context.Background(), "test", "model", cliproxyexecutor.Options{}, accounts[1:])
	if err != nil || picked.ID != "b" {
		t.Fatalf("failed account must be skipped immediately: %v", err)
	}
}
