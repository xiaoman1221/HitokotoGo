package httpapi

import (
	"net/http"
	"strings"
	"time"

	"HitokotoGo/internal/quote"

	"github.com/gin-gonic/gin"
)

type favoriteRequest struct {
	UUID string `json:"uuid" binding:"required"`
}

type favoriteItem struct {
	UUID      string          `json:"uuid"`
	CreatedAt time.Time       `json:"created_at"`
	Sentence  *quote.Sentence `json:"sentence"`
}

func (s *Server) listFavorites(c *gin.Context) {
	records, err := s.users.Favorites(c.Request.Context(), currentUserID(c))
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "读取收藏失败")
		return
	}
	items := make([]favoriteItem, 0, len(records))
	for _, record := range records {
		item := favoriteItem{UUID: record.SentenceUUID, CreatedAt: record.CreatedAt}
		if sentence, ok := s.quotes.ByUUID(record.SentenceUUID); ok {
			copy := sentence
			item.Sentence = &copy
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) addFavorite(c *gin.Context) {
	var request favoriteRequest
	if err := c.ShouldBindJSON(&request); err != nil || len(strings.TrimSpace(request.UUID)) > 64 {
		abortError(c, http.StatusBadRequest, "validation_error", "缺少有效的句子 UUID")
		return
	}
	request.UUID = strings.TrimSpace(request.UUID)
	if !s.quotes.Has(request.UUID) {
		notFound(c)
		return
	}
	created, err := s.users.AddFavorite(c.Request.Context(), currentUserID(c), request.UUID)
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "收藏失败")
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, gin.H{"data": gin.H{"uuid": request.UUID, "created": created}})
}

func (s *Server) removeFavorite(c *gin.Context) {
	removed, err := s.users.RemoveFavorite(c.Request.Context(), currentUserID(c), c.Param("uuid"))
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "取消收藏失败")
		return
	}
	if !removed {
		notFound(c)
		return
	}
	c.Status(http.StatusNoContent)
}
