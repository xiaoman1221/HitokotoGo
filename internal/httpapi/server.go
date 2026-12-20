package httpapi

import (
	"io/fs"
	"net/http"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/config"
	"HitokotoGo/internal/metrics"
	"HitokotoGo/internal/quote"
	"HitokotoGo/internal/repository"

	"github.com/gin-gonic/gin"
)

type Server struct {
	cfg     config.Config
	quotes  *quote.Store
	users   *repository.Users
	auth    *auth.Service
	tokens  *auth.Tokens
	metrics *metrics.Collector
	assets  fs.FS
}

func New(cfg config.Config, quotes *quote.Store, users *repository.Users, authService *auth.Service, tokens *auth.Tokens, collector *metrics.Collector, assets fs.FS) *Server {
	return &Server{cfg: cfg, quotes: quotes, users: users, auth: authService, tokens: tokens, metrics: collector, assets: assets}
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
	api.POST("/auth/register", s.register)
	api.POST("/auth/login", s.login)

	protected := api.Group("")
	protected.Use(requireJWT(s.tokens))
	protected.GET("/auth/me", s.me)
	protected.GET("/favorites", s.listFavorites)
	protected.POST("/favorites", s.addFavorite)
	protected.DELETE("/favorites/:uuid", s.removeFavorite)

	router.NoRoute(s.frontend)
	return router
}
