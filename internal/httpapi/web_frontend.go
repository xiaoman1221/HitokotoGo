package httpapi

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"HitokotoGo/internal/quote"

	"github.com/gin-gonic/gin"
)

type runtimeConfigResponse struct {
	RefreshInterval   int             `json:"refresh_interval"`
	BackgroundRefresh bool            `json:"background_refresh"`
	BackgroundAPI     string          `json:"background_api"`
	NoRefresh         bool            `json:"no_refresh"`
	InitialSentence   *quote.Sentence `json:"initial_sentence"`
}

func (s *Server) clientConfig(c *gin.Context) {
	uuid := c.Query("uuid")
	var initial *quote.Sentence
	if uuid != "" {
		if sentence, ok := s.quotes.ByUUID(uuid); ok {
			copy := sentence
			initial = &copy
		}
	}
	c.JSON(http.StatusOK, runtimeConfigResponse{
		RefreshInterval: s.cfg.RefreshMillis, BackgroundRefresh: s.cfg.BackgroundRefresh,
		BackgroundAPI: s.cfg.BackgroundAPI, NoRefresh: uuid != "", InitialSentence: initial,
	})
}

// frontend 托管 Vite 构建产物，并为首页、统计和文档路由提供 SPA 回退。
func (s *Server) frontend(c *gin.Context) {
	requestPath := c.Request.URL.Path
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		abortError(c, http.StatusMethodNotAllowed, "method_not_allowed", "不支持该请求方法")
		return
	}
	if requestPath == "/api" || strings.HasPrefix(requestPath, "/api/") || requestPath == "/v2" || strings.HasPrefix(requestPath, "/v2/") || requestPath == "/healthz" {
		notFound(c)
		return
	}
	webRoot, err := filepath.Abs(s.cfg.WebDir)
	if err != nil {
		notFound(c)
		return
	}
	cleanURL := strings.TrimPrefix(path.Clean("/"+requestPath), "/")
	if cleanURL != "." && cleanURL != "" {
		if strings.Contains(cleanURL, "\\") || strings.Contains(cleanURL, ":") {
			notFound(c)
			return
		}
		candidate := filepath.Join(webRoot, filepath.FromSlash(cleanURL))
		if relative, relErr := filepath.Rel(webRoot, candidate); relErr != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			notFound(c)
			return
		}
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			if strings.HasPrefix(requestPath, "/assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				c.Header("Cache-Control", "no-cache")
			}
			c.File(candidate)
			return
		}
	}
	index := filepath.Join(webRoot, "index.html")
	if _, err := os.Stat(index); err != nil {
		c.String(http.StatusNotFound, fmt.Sprintf("前端尚未构建，请运行 cd web && npm run build（查找目录：%s）", webRoot))
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.File(index)
}
