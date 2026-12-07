// Package usagestats aggregates in-memory token and request counters for the
// management API. It consumes the same usage records published to plugins and
// keeps cumulative totals since process start. Data is lost on restart.
package usagestats

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/logging"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/redisqueue"
	coreusage "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
)

const (
	modalityText  = "text"
	modalityImage = "image"

	maxTrackedModels  = 512
	maxReturnedModels = 12
)

type tokenTotals struct {
	Total     int64 `json:"total"`
	Input     int64 `json:"input"`
	Output    int64 `json:"output"`
	Reasoning int64 `json:"reasoning"`
	Cached    int64 `json:"cached"`
}

func (t *tokenTotals) add(detail coreusage.Detail) {
	t.Total += detail.TotalTokens
	t.Input += detail.InputTokens
	t.Output += detail.OutputTokens
	t.Reasoning += detail.ReasoningTokens
	t.Cached += detail.CachedTokens
}

type bucketStats struct {
	Requests int64       `json:"requests"`
	Success  int64       `json:"success"`
	Failed   int64       `json:"failed"`
	Tokens   tokenTotals `json:"tokens"`
}

type modelStat struct {
	Name     string `json:"name"`
	Requests int64  `json:"requests"`
	Tokens   int64  `json:"tokens"`
}

// Snapshot is the JSON contract returned by the usage stats endpoint.
type Snapshot struct {
	Enabled    bool                   `json:"enabled"`
	StartedAt  time.Time              `json:"started_at"`
	Requests   int64                  `json:"requests"`
	Success    int64                  `json:"success"`
	Failed     int64                  `json:"failed"`
	Tokens     tokenTotals            `json:"tokens"`
	Modalities map[string]bucketStats `json:"modalities"`
	Models     []modelStat            `json:"models"`
}

var (
	mu         sync.RWMutex
	startedAt  = time.Now()
	requests   int64
	successes  int64
	failures   int64
	tokens     tokenTotals
	modalities = map[string]*bucketStats{
		modalityText:  {},
		modalityImage: {},
	}
	modelStats = make(map[string]*modelStat)
)

type plugin struct{}

func init() {
	coreusage.RegisterPlugin(&plugin{})
}

func (p *plugin) HandleUsage(ctx context.Context, record coreusage.Record) {
	if p == nil || !redisqueue.UsageStatisticsEnabled() {
		return
	}

	detail := coreusage.EnsureTokenBreakdownForProvider(record.Detail, record.Provider, record.ExecutorType)
	failed := record.Failed
	if !failed {
		status := logging.GetResponseStatus(ctx)
		failed = status >= 400
	}

	modality := modalityFor(ctx, record)
	modelName := strings.TrimSpace(record.Model)
	if modelName == "" {
		modelName = strings.TrimSpace(record.Alias)
	}
	if modelName == "" {
		modelName = "unknown"
	}

	mu.Lock()
	defer mu.Unlock()

	requests++
	if failed {
		failures++
	} else {
		successes++
	}
	tokens.add(detail)

	bucket := modalities[modality]
	if bucket == nil {
		bucket = &bucketStats{}
		modalities[modality] = bucket
	}
	bucket.Requests++
	if failed {
		bucket.Failed++
	} else {
		bucket.Success++
	}
	bucket.Tokens.add(detail)

	model := modelStats[modelName]
	if model == nil {
		if len(modelStats) >= maxTrackedModels {
			return
		}
		model = &modelStat{Name: modelName}
		modelStats[modelName] = model
	}
	model.Requests++
	model.Tokens += detail.TotalTokens
}

// modalityFor classifies a usage record as image generation or text generation.
// The downstream endpoint is authoritative; model names and image counts are
// fallbacks for paths that do not carry an /images/ route.
func modalityFor(ctx context.Context, record coreusage.Record) string {
	endpoint := strings.ToLower(logging.GetEndpoint(ctx))
	if strings.Contains(endpoint, "/images/") {
		return modalityImage
	}
	if record.Detail.ImageCount != nil && *record.Detail.ImageCount > 0 {
		return modalityImage
	}
	modelNames := strings.ToLower(record.Model + " " + record.Alias + " " + record.ResponseModel)
	if strings.Contains(modelNames, "image") {
		return modalityImage
	}
	return modalityText
}

// Current returns a consistent copy of the aggregated counters.
func Current() Snapshot {
	mu.RLock()
	defer mu.RUnlock()

	snap := Snapshot{
		Enabled:    redisqueue.UsageStatisticsEnabled(),
		StartedAt:  startedAt,
		Requests:   requests,
		Success:    successes,
		Failed:     failures,
		Tokens:     tokens,
		Modalities: make(map[string]bucketStats, len(modalities)),
	}
	for key, bucket := range modalities {
		if bucket == nil {
			continue
		}
		snap.Modalities[key] = *bucket
	}

	list := make([]modelStat, 0, len(modelStats))
	for _, stat := range modelStats {
		if stat == nil {
			continue
		}
		list = append(list, *stat)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Tokens != list[j].Tokens {
			return list[i].Tokens > list[j].Tokens
		}
		if list[i].Requests != list[j].Requests {
			return list[i].Requests > list[j].Requests
		}
		return list[i].Name < list[j].Name
	})
	if len(list) > maxReturnedModels {
		list = list[:maxReturnedModels]
	}
	snap.Models = list
	return snap
}
