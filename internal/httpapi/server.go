package httpapi

import (
	"io/fs"
	"net/http"
	"sync"
	"time"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/config"
	"HitokotoGo/internal/metrics"
	"HitokotoGo/internal/oauthgo"
	"HitokotoGo/internal/quote"
	"HitokotoGo/internal/repository"
	"HitokotoGo/internal/settings"

	"github.com/gin-gonic/gin"
)

type Server struct {
	cfg      config.Config
	quotes   *quote.Store
	users    *repository.Users
	auth     *auth.Service
	tokens   *auth.Tokens
	metrics  *metrics.Collector
	assets   fs.FS
	settings *settings.Service
	updater  *quote.Updater
	oauth    *oauthgo.Client

	oauthMu        sync.Mutex
	oauthCacheKey  string
	oauthCacheAt   time.Time
	oauthCacheList []oauthgo.Provider
}

func New(cfg config.Config, quotes *quote.Store, users *repository.Users, authService *auth.Service, tokens *auth.Tokens, collector *metrics.Collector, assets fs.FS, settingsService *settings.Service, updater *quote.Updater) *Server {
	return &Server{
		cfg: cfg, quotes: quotes, users: users, auth: authService, tokens: tokens,
		metrics: collector, assets: assets, settings: settingsService, updater: updater,
		oauth: oauthgo.NewClient(),
	}
}

func (s *Server) Router() *gin.Engine {
	if s.cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
	router.Use(gin.Recovery(), securityHeaders(), limitRequestBody())
	router.MaxMultipartMemory = 8 << 20

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	trackedQuote := func(c *gin.Context) {
		done := s.metrics.Begin()
		defer done()
		s.quote(c)
	}
	router.GET("/v2", trackedQuote)
	router.GET("/stats/data", s.stats)

	api := router.Group("/api/v1")
	api.GET("/quote", trackedQuote)
	api.GET("/categories", s.categories)
	api.GET("/sentences/:uuid", s.sentence)
	api.GET("/stats", s.stats)
	api.GET("/client-config", s.clientConfig)
	api.GET("/setup/status", s.setupStatus)
	api.POST("/setup", s.setup)
	api.POST("/auth/register", s.register)
	api.POST("/auth/login", s.login)
	api.GET("/auth/oauth/providers", s.oauthProviders)
	api.GET("/auth/oauth/callback", s.oauthCallback)
	api.GET("/auth/oauth/start/:provider", s.oauthStart)
	api.POST("/auth/oauth/bind/:provider", requireJWT(s.tokens), s.oauthBindStart)
	api.GET("/auth/oauth/accounts", requireJWT(s.tokens), s.oauthAccounts)
	api.DELETE("/auth/oauth/accounts/:provider", requireJWT(s.tokens), s.oauthUnbind)

	protected := api.Group("")
	protected.Use(requireJWT(s.tokens))
	protected.GET("/auth/me", s.me)
	protected.GET("/auth/api-key", s.getAPIKey)
	protected.POST("/auth/api-key", s.generateAPIKey)
	protected.DELETE("/auth/api-key", s.deleteAPIKey)
	protected.GET("/favorites", s.listFavorites)
	protected.POST("/favorites", s.addFavorite)
	protected.DELETE("/favorites/:uuid", s.removeFavorite)

	admin := protected.Group("/admin")
	admin.Use(s.requireSuperAdmin)
	admin.GET("/settings", s.adminGetSettings)
	admin.PUT("/settings", s.adminUpdateSettings)
	admin.GET("/users", s.adminUsers)
	admin.POST("/quotes/sync", s.adminSyncQuotes)

	router.NoRoute(s.frontend)
	return router
}

func (s *Server) applyRuntimeSettings() {
	if s.settings == nil {
		return
	}
	if s.tokens != nil {
		if ttl := s.settings.Duration("auth.jwt_ttl"); ttl > 0 {
			s.tokens.SetTTL(ttl)
		}
	}
	if s.updater != nil {
		s.updater.SetBaseURL(s.settings.String("quotes.sentences_url"))
	}
	s.oauthMu.Lock()
	s.oauthCacheKey = ""
	s.oauthCacheAt = time.Time{}
	s.oauthCacheList = nil
	s.oauthMu.Unlock()
}
