package auth

import (
	"context"
	"sync"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// BatchRoundRobinSelector rotates over the entire eligible pool after a configurable batch.
// It intentionally uses the custom-selector path so scheduler fast paths cannot bypass batching.
type BatchRoundRobinSelector struct {
	BatchSize int
	mu        sync.Mutex
	states    map[string]batchRotation
}

type batchRotation struct {
	id   string
	used int
}

func (s *BatchRoundRobinSelector) Pick(ctx context.Context, provider, model string, opts cliproxyexecutor.Options, auths []*Auth) (*Auth, error) {
	available, err := getAvailableAuths(auths, provider, model, time.Now())
	if err != nil {
		return nil, err
	}
	available = preferCodexWebsocketAuths(ctx, provider, available)
	key := provider + ":" + canonicalModelKey(model)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.states == nil || len(s.states) >= 4096 {
		s.states = make(map[string]batchRotation)
	}
	previous := s.states[key]
	if previous.used < s.BatchSize {
		for _, candidate := range available {
			if candidate.ID == previous.id {
				previous.used++
				s.states[key] = previous
				return candidate, nil
			}
		}
	}
	picked := available[successorIndex(available, previous.id)]
	s.states[key] = batchRotation{id: picked.ID, used: 1}
	return picked, nil
}
