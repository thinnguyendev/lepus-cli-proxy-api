package management

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/usagestats"
)

// GetUsageStats returns cumulative token/request counters aggregated in memory
// since process start. Counters reset when the service restarts.
func (h *Handler) GetUsageStats(c *gin.Context) {
	c.JSON(http.StatusOK, usagestats.Current())
}
