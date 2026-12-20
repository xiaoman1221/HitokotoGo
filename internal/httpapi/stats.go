package httpapi

import (
	"net/http"
	"runtime"

	"HitokotoGo/internal/metrics"
	"HitokotoGo/internal/quote"

	"github.com/gin-gonic/gin"
)

type statsResponse struct {
	Total         int                   `json:"total"`
	BundleVersion string                `json:"bundle_version"`
	Categories    []quote.CategoryCount `json:"categories"`
	UserCount     int64                 `json:"user_count"`
	FavoriteCount int64                 `json:"favorite_count"`
	MemoryMB      float64               `json:"memory_mb"`
	Goroutines    int                   `json:"goroutines"`
	metrics.Snapshot
}

func (s *Server) stats(c *gin.Context) {
	total, version, categories := s.quotes.Stats()
	users, favorites, err := s.users.Count(c.Request.Context())
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "读取统计数据失败")
		return
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	c.JSON(http.StatusOK, statsResponse{
		Total: total, BundleVersion: version, Categories: categories,
		UserCount: users, FavoriteCount: favorites,
		MemoryMB: float64(memory.Alloc) / 1024 / 1024, Goroutines: runtime.NumGoroutine(),
		Snapshot: s.metrics.Snapshot(),
	})
}
