package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"HitokotoGo/internal/quote"

	"github.com/gin-gonic/gin"
)

type runtimeConfigResponse struct {
	SiteName          string          `json:"site_name"`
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
	refreshMillis := s.cfg.RefreshMillis
	backgroundRefresh := s.cfg.BackgroundRefresh
	backgroundAPI := s.cfg.BackgroundAPI
	siteName := s.cfg.SiteName
	if s.settings != nil {
		if value := s.settings.Int("home.refresh_interval"); value > 0 {
			refreshMillis = value
		}
		backgroundRefresh = s.settings.Bool("home.background_refresh")
		if value := s.settings.String("home.background_api"); value != "" {
			backgroundAPI = value
		}
		if value := s.settings.String("site.name"); value != "" {
			siteName = value
		}
	}
	c.JSON(http.StatusOK, runtimeConfigResponse{
		SiteName: siteName, RefreshInterval: refreshMillis, BackgroundRefresh: backgroundRefresh,
		BackgroundAPI: backgroundAPI, NoRefresh: uuid != "", InitialSentence: initial,
	})
}

// frontend 从内嵌文件系统托管 Vite 构建产物，并为首页、统计和文档路由提供 SPA 回退。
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
	cleanURL := strings.TrimPrefix(path.Clean("/"+requestPath), "/")
	if cleanURL != "." && cleanURL != "" {
		if strings.Contains(cleanURL, "\\") || strings.Contains(cleanURL, ":") || strings.HasPrefix(cleanURL, ".") || strings.Contains(cleanURL, "/.") {
			notFound(c)
			return
		}
		if info, statErr := fs.Stat(s.assets, cleanURL); statErr == nil && !info.IsDir() {
			if strings.HasPrefix(requestPath, "/assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				c.Header("Cache-Control", "no-cache")
			}
			c.FileFromFS(cleanURL, http.FS(s.assets))
			return
		}
	}
	index, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		c.String(http.StatusNotFound, "前端尚未构建，请运行 cd web && npm run build 后重新编译后端")
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", index)
}
