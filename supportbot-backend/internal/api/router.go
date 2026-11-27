package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nimbalkar/supportbot/internal/api/handlers"
	"github.com/nimbalkar/supportbot/internal/api/middleware"
	"github.com/nimbalkar/supportbot/internal/ratelimit"
)

func NewRouter(
	chatHandler *handlers.ChatHandler,
	voiceHandler *handlers.VoiceHandler,
	apiKeyAuth *middleware.APIKeyAuth,
	limiter *ratelimit.RedisLimiter,
	adminAuth *middleware.AdminAuth,
	adminHandler *handlers.AdminHandler,
	authHandler *handlers.AuthHandler,
	allowedOrigins []string,
) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestLoggingMiddleware())
	router.Use(securityHeadersMiddleware())
	router.Use(corsMiddleware(allowedOrigins))

	router.GET("/health", handlers.HealthHandler)

	auth := router.Group("/v1/auth")
	auth.POST("/login", authHandler.Login)
	auth.POST("/signup", authHandler.Signup)
	auth.GET("/me", adminAuth.Middleware(), authHandler.Me)
	auth.POST("/logout", adminAuth.Middleware(), authHandler.Logout)

	public := router.Group("/v1/bots/:bot_id")
	public.POST("/chat",
		apiKeyAuth.Middleware(),
		middleware.RateLimitMiddleware(limiter),
		chatHandler.Chat,
	)
	public.POST("/chat/stream",
		apiKeyAuth.Middleware(),
		middleware.RateLimitMiddleware(limiter),
		chatHandler.ChatStream,
	)
	public.POST("/voice/transcribe", apiKeyAuth.Middleware(), middleware.RateLimitMiddleware(limiter), voiceHandler.Transcribe)
	public.POST("/voice/speak", apiKeyAuth.Middleware(), middleware.RateLimitMiddleware(limiter), voiceHandler.Speak)
	public.OPTIONS("/chat",
		apiKeyAuth.Middleware(),
		func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		},
	)
	public.OPTIONS("/chat/stream",
		apiKeyAuth.Middleware(),
		func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		},
	)
	if adminAuth != nil && adminHandler != nil {
		admin := router.Group("/v1/admin", adminAuth.Middleware())
		admin.POST("/bots", adminHandler.CreateBot)
		admin.GET("/dashboard/overview", adminHandler.GetDashboardOverview)
		admin.GET("/bots", adminHandler.ListBots)
		admin.GET("/bots/:bot_id", adminHandler.GetBot)
		admin.GET("/bots/:bot_id/stats", adminHandler.GetBotStats)
		admin.DELETE("/bots/:bot_id/cache", adminHandler.ClearBotCache)
		admin.PATCH("/bots/:bot_id", adminHandler.UpdateBot)
		admin.DELETE("/bots/:bot_id", adminHandler.DeleteBot)
		admin.GET("/bots/:bot_id/config", adminHandler.GetBotConfig)
		admin.PUT("/bots/:bot_id/config", adminHandler.PutBotConfig)
		admin.POST("/bots/:bot_id/documents", adminHandler.UploadDocument)
		admin.GET("/bots/:bot_id/documents", adminHandler.ListDocuments)
		admin.GET("/bots/:bot_id/documents/:document_id", adminHandler.GetDocument)
		admin.DELETE("/bots/:bot_id/documents/:document_id", adminHandler.DeleteDocument)
		admin.POST("/bots/:bot_id/api-keys", adminHandler.CreateAPIKey)
		admin.GET("/bots/:bot_id/api-keys", adminHandler.ListAPIKeys)
		admin.DELETE("/bots/:bot_id/api-keys/:key_id", adminHandler.RevokeAPIKey)
		admin.GET("/bots/:bot_id/conversations", adminHandler.ListConversations)
		admin.GET("/bots/:bot_id/conversations/:conversation_id", adminHandler.GetConversation)
	}
	return router
}

func securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if len(requestID) < 8 || len(requestID) > 128 {
			requestID = newRequestID()
		}
		c.Set("request_id", requestID)
		c.Header("X-Request-ID", requestID)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

func requestLoggingMiddleware() gin.HandlerFunc {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	return func(c *gin.Context) {
		start := time.Now()
		requestID := c.GetHeader("X-Request-ID")
		c.Next()
		attrs := []any{
			"type", "http_request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if requestID != "" {
			attrs = append(attrs, "request_id", requestID)
		}
		logger.Info("http request", attrs...)
	}
}

func newRequestID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

func corsMiddleware(allowedOrigins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		isPublicBotRoute := strings.HasPrefix(c.Request.URL.Path, "/v1/bots/")

		// Public bot routes validate real requests against the API key's own
		// allowed-origin list in APIKeyAuth. Let browsers preflight these routes
		// before that middleware runs; the preflight itself carries no API key.
		if isPublicBotRoute {
			if origin != "" {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
				c.Header("Access-Control-Allow-Methods", "POST, OPTIONS")
			}
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
			c.Next()
			return
		}

		if origin != "" {
			allowed := false

			for _, o := range allowedOrigins {
				if strings.TrimRight(strings.TrimSpace(o), "/") ==
					strings.TrimRight(origin, "/") {
					allowed = true
					break
				}
			}

			if !allowed {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"error":  "origin_not_allowed",
					"origin": origin,
				})
				return
			}

			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers",
				"Authorization, Content-Type, X-API-Key")
			c.Header("Access-Control-Allow-Methods",
				"GET, POST, PATCH, PUT, DELETE, OPTIONS")
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
