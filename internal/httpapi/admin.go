package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"HitokotoGo/internal/model"
	"HitokotoGo/internal/repository"
	"HitokotoGo/internal/settings"

	"github.com/gin-gonic/gin"
)

func (s *Server) requireSuperAdmin(c *gin.Context) {
	user, err := s.auth.ByID(c.Request.Context(), currentUserID(c))
	if err != nil {
		if repository.IsNotFound(err) {
			abortError(c, http.StatusUnauthorized, "invalid_token", "账户不存在")
		} else {
			abortError(c, http.StatusInternalServerError, "internal_error", "读取账户失败")
		}
		c.Abort()
		return
	}
	if user.Role != model.RoleSuperAdmin {
		abortError(c, http.StatusForbidden, "forbidden", "需要超级管理员权限")
		c.Abort()
		return
	}
	c.Next()
}

func (s *Server) adminGetSettings(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"settings": s.settings.Snapshot(),
	}})
}

type updateSettingsRequest struct {
	Values map[string]any `json:"values"`
}

func (s *Server) adminUpdateSettings(c *gin.Context) {
	var request updateSettingsRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.Values == nil {
		abortError(c, http.StatusBadRequest, "validation_error", "请求体需要包含 values 对象")
		return
	}
	updates := make(map[string]string, len(request.Values))
	for key, raw := range request.Values {
		value, err := settingValueToString(raw)
		if err != nil {
			abortError(c, http.StatusBadRequest, "validation_error", fmt.Sprintf("设置项 %s 的值格式无效", key))
			return
		}
		updates[key] = value
	}
	if err := s.settings.Update(c.Request.Context(), updates); err != nil {
		var validation *settings.ValidationError
		if errors.As(err, &validation) {
			abortError(c, http.StatusBadRequest, "validation_error", validation.Message)
			return
		}
		abortError(c, http.StatusInternalServerError, "internal_error", "保存设置失败")
		return
	}
	s.applyRuntimeSettings()
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"settings": s.settings.Snapshot(),
	}})
}

func settingValueToString(raw any) (string, error) {
	switch value := raw.(type) {
	case nil:
		return "", nil
	case string:
		return value, nil
	case bool:
		return strconv.FormatBool(value), nil
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return "", fmt.Errorf("invalid number")
		}
		if math.Trunc(value) == value {
			return strconv.FormatInt(int64(value), 10), nil
		}
		return strconv.FormatFloat(value, 'f', -1, 64), nil
	case json.Number:
		return value.String(), nil
	default:
		return "", fmt.Errorf("unsupported value type %T", raw)
	}
}

type adminUserItem struct {
	ID             uint      `json:"id"`
	Username       string    `json:"username"`
	Email          string    `json:"email"`
	Role           string    `json:"role"`
	CreatedAt      time.Time `json:"created_at"`
	FavoriteCount  int64     `json:"favorite_count"`
	APIKeyPrefix   string    `json:"api_key_prefix,omitempty"`
	OAuthProviders []string  `json:"oauth_providers"`
}

func (s *Server) adminUsers(c *gin.Context) {
	ctx := c.Request.Context()
	users, err := s.users.List(ctx)
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "读取用户列表失败")
		return
	}
	items := make([]adminUserItem, 0, len(users))
	for _, user := range users {
		item := adminUserItem{
			ID: user.ID, Username: user.Username, Email: user.Email, Role: user.Role,
			CreatedAt: user.CreatedAt, OAuthProviders: []string{},
		}
		if item.Role == "" {
			item.Role = model.RoleUser
		}
		if count, countErr := s.users.FavoriteCount(ctx, user.ID); countErr == nil {
			item.FavoriteCount = count
		}
		if key, keyErr := s.users.APIKeyByUserID(ctx, user.ID); keyErr == nil {
			item.APIKeyPrefix = key.KeyPrefix
		}
		if providers, providerErr := s.users.OAuthProvidersByUserID(ctx, user.ID); providerErr == nil && len(providers) > 0 {
			item.OAuthProviders = providers
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) adminSyncQuotes(c *gin.Context) {
	if s.updater == nil {
		abortError(c, http.StatusServiceUnavailable, "sync_unavailable", "当前实例未启用句子包同步")
		return
	}
	s.updater.SetBaseURL(s.settings.String("quotes.sentences_url"))
	changed, err := s.updater.Sync()
	if err != nil {
		abortError(c, http.StatusBadGateway, "sync_failed", "同步句子包失败："+err.Error())
		return
	}
	if changed {
		if err := s.quotes.Reload(); err != nil {
			abortError(c, http.StatusInternalServerError, "reload_failed", "句子包已更新但重新加载失败："+err.Error())
			return
		}
	}
	total, version, _ := s.quotes.Stats()
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"changed": changed, "total": total, "bundle_version": version,
	}})
}
