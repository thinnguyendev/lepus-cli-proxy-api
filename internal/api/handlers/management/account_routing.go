package management

import (
	"github.com/gin-gonic/gin"
)

func (h *Handler) GetAccountRouting(c *gin.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	strategy, ok := normalizeRoutingStrategy(h.cfg.Routing.Strategy)
	if !ok {
		strategy = "round-robin"
	}
	batch, concurrency := h.cfg.Routing.RotationBatchSize, h.cfg.Routing.ZAIStartConcurrency
	if batch < 1 {
		batch = 1
	}
	if concurrency < 1 {
		concurrency = 1
	}
	c.JSON(200, gin.H{"strategy": strategy, "batch_size": batch, "max_credentials": h.cfg.MaxRetryCredentials, "retry_rounds": h.cfg.RequestRetry, "cooldown_wait_seconds": h.cfg.MaxRetryInterval, "zai_concurrency": concurrency, "session_affinity": h.cfg.Routing.SessionAffinity})
}

func (h *Handler) PutAccountRouting(c *gin.Context) {
	var body struct {
		Strategy    string `json:"strategy"`
		Batch       *int   `json:"batch_size"`
		Max         *int   `json:"max_credentials"`
		Retry       *int   `json:"retry_rounds"`
		Wait        *int   `json:"cooldown_wait_seconds"`
		Concurrency *int   `json:"zai_concurrency"`
		Affinity    *bool  `json:"session_affinity"`
	}
	if c.ShouldBindJSON(&body) != nil || body.Batch == nil || body.Max == nil || body.Retry == nil || body.Wait == nil || body.Concurrency == nil || body.Affinity == nil {
		c.JSON(400, gin.H{"error": "all routing settings are required"})
		return
	}
	strategy, ok := normalizeRoutingStrategy(body.Strategy)
	if !ok || *body.Batch < 1 || *body.Batch > 100 || *body.Max < 0 || *body.Retry < 0 || *body.Retry > 10 || *body.Wait < 0 || *body.Wait > 3600 || *body.Concurrency < 1 || *body.Concurrency > 8 {
		c.JSON(400, gin.H{"error": "invalid account routing settings"})
		return
	}
	h.mu.Lock()
	oldRouting, oldMax, oldRetry, oldWait := h.cfg.Routing, h.cfg.MaxRetryCredentials, h.cfg.RequestRetry, h.cfg.MaxRetryInterval
	h.cfg.Routing.Strategy, h.cfg.Routing.RotationBatchSize, h.cfg.Routing.ZAIStartConcurrency, h.cfg.Routing.SessionAffinity = strategy, *body.Batch, *body.Concurrency, *body.Affinity
	h.cfg.MaxRetryCredentials, h.cfg.RequestRetry, h.cfg.MaxRetryInterval = *body.Max, *body.Retry, *body.Wait
	snapshot, saved := h.saveConfigAndSnapshotLocked(c)
	if !saved {
		h.cfg.Routing, h.cfg.MaxRetryCredentials, h.cfg.RequestRetry, h.cfg.MaxRetryInterval = oldRouting, oldMax, oldRetry, oldWait
	}
	h.mu.Unlock()
	if !saved {
		return
	}
	h.reloadConfigAfterManagementSave(c.Request.Context(), snapshot)
	c.JSON(200, gin.H{"status": "ok"})
}
