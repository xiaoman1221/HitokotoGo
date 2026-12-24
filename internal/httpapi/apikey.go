package httpapi

import (
	"net/http"
	"strings"
	"time"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/model"
	"HitokotoGo/internal/repository"

	"github.com/gin-gonic/gin"
)

type apiKeyInfo struct {
	HasKey    bool       `json:"has_key"`
	Prefix    string     `json:"prefix,omitempty"`
	APIKey    string     `json:"api_key,omitempty"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
}

func (s *Server) getAPIKey(c *gin.Context) {
	record, err := s.users.APIKeyByUserID(c.Request.Context(), currentUserID(c))
	if err != nil {
		if repository.IsNotFound(err) {
			c.JSON(http.StatusOK, gin.H{"data": apiKeyInfo{HasKey: false}})
			return
		}
		abortError(c, http.StatusInternalServerError, "internal_error", "读取 API Key 失败")
		return
	}
	created := record.CreatedAt
	c.JSON(http.StatusOK, gin.H{"data": apiKeyInfo{HasKey: true, Prefix: record.KeyPrefix, CreatedAt: &created}})
}

func (s *Server) generateAPIKey(c *gin.Context) {
	plain, hash, prefix, err := auth.GenerateAPIKey()
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "生成 API Key 失败")
		return
	}
	record := &model.APIKey{UserID: currentUserID(c), KeyHash: hash, KeyPrefix: prefix}
	if err := s.users.ReplaceAPIKey(c.Request.Context(), record); err != nil {
		if repository.IsConflict(err) {
			// Regenerate once in the astronomically unlikely event of a hash collision.
			plain, hash, prefix, err = auth.GenerateAPIKey()
			if err != nil {
				abortError(c, http.StatusInternalServerError, "internal_error", "生成 API Key 失败")
				return
			}
			record = &model.APIKey{UserID: currentUserID(c), KeyHash: hash, KeyPrefix: prefix}
			err = s.users.ReplaceAPIKey(c.Request.Context(), record)
		}
		if err != nil {
			abortError(c, http.StatusInternalServerError, "internal_error", "保存 API Key 失败")
			return
		}
	}
	created := record.CreatedAt
	c.JSON(http.StatusCreated, gin.H{"data": apiKeyInfo{
		HasKey: true, Prefix: prefix, APIKey: plain, CreatedAt: &created,
	}})
}

func (s *Server) deleteAPIKey(c *gin.Context) {
	if err := s.users.DeleteAPIKey(c.Request.Context(), currentUserID(c)); err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "删除 API Key 失败")
		return
	}
	c.Status(http.StatusNoContent)
}

// requestAPIKey extracts an optional personal API key from query, header or
// Bearer authorization.
func requestAPIKey(c *gin.Context) (string, bool) {
	for _, value := range []string{c.Query("key"), c.Query("api_key")} {
		if key := strings.TrimSpace(value); key != "" {
			return key, true
		}
	}
	if key := strings.TrimSpace(c.GetHeader("X-API-Key")); key != "" {
		return key, true
	}
	if parts := strings.Fields(c.GetHeader("Authorization")); len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		if key := strings.TrimSpace(parts[1]); key != "" {
			return key, true
		}
	}
	return "", false
}

// resolveQuoteKey validates the supplied key and returns the owner's favorite
// sentence UUIDs. ok is false only after an error response has been written.
func (s *Server) resolveQuoteKey(c *gin.Context, required bool) (favoriteUUIDs []string, ok bool) {
	key, provided := requestAPIKey(c)
	if !provided {
		if required {
			officialFailure(c, http.StatusUnauthorized, "缺少 API Key，请通过 key 参数或 X-API-Key 请求头提供")
			return nil, false
		}
		return nil, true
	}
	if len(key) < 8 || len(key) > 200 {
		officialFailure(c, http.StatusUnauthorized, "API Key 无效")
		return nil, false
	}
	record, err := s.users.APIKeyByHash(c.Request.Context(), auth.HashAPIKey(key))
	if err != nil {
		if repository.IsNotFound(err) {
			officialFailure(c, http.StatusUnauthorized, "API Key 无效")
			return nil, false
		}
		officialFailure(c, http.StatusInternalServerError, "服务器繁忙，请稍后再试。")
		return nil, false
	}
	uuids, err := s.users.FavoriteUUIDs(c.Request.Context(), record.UserID)
	if err != nil {
		officialFailure(c, http.StatusInternalServerError, "服务器繁忙，请稍后再试。")
		return nil, false
	}
	return uuids, true
}
