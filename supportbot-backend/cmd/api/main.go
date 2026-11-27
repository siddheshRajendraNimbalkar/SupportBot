package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	apihttp "github.com/nimbalkar/supportbot/internal/api"
	apihandlers "github.com/nimbalkar/supportbot/internal/api/handlers"
	apimiddleware "github.com/nimbalkar/supportbot/internal/api/middleware"
	"github.com/nimbalkar/supportbot/internal/auth"
	"github.com/nimbalkar/supportbot/internal/chat"
	"github.com/nimbalkar/supportbot/internal/config"
	"github.com/nimbalkar/supportbot/internal/llm"
	"github.com/nimbalkar/supportbot/internal/queue"
	"github.com/nimbalkar/supportbot/internal/ratelimit"
	"github.com/nimbalkar/supportbot/internal/retrieval"
	"github.com/nimbalkar/supportbot/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup configuration error: %v\n", err)
		os.Exit(1)
	}
	provider, err := cfg.NewLLMProvider()
	if err != nil {
		fmt.Fprintf(os.Stderr, "LLM provider initialization error: %v\n", err)
		os.Exit(1)
	}
	if ollama, ok := provider.(*llm.OllamaProvider); ok {
		if err := ollama.Check(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "LLM readiness error: %v\n", err)
			os.Exit(1)
		}
	}
	databaseConfig, err := store.DatabaseConfigFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "database configuration error: %v\n", err)
		os.Exit(1)
	}
	database, err := store.OpenDatabase(context.Background(), databaseConfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "database startup error: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()
	repository := store.NewRepository(database)

	redisClient, err := queue.OpenRedis(context.Background(), cfg.RedisURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Redis startup error: %v\n", err)
		os.Exit(1)
	}
	defer redisClient.Close()

	retriever := retrieval.NewService(provider, repository, cfg.EmbeddingDimensions)
	queryPrefix, _ := llm.EmbedPrefixes(cfg.EmbedModel)
	retriever.SetQueryPrefix(queryPrefix)
	botStore := chat.NewPostgresBotStore(repository)
	historyStore := chat.NewPostgresHistoryStore(repository)
	persistence := chat.NewPostgresConversationPersistence(repository)
	orchestrator := chat.NewService(botStore, retriever, provider, historyStore, persistence)
	var chatOrchestrator apihandlers.ChatOrchestrator = orchestrator
	if cfg.SemanticCacheEnabled {
		chatOrchestrator = chat.NewSemanticCache(orchestrator, provider, repository, botStore,
			chat.WithThreshold(cfg.SemanticCacheThreshold),
			chat.WithTTL(cfg.SemanticCacheTTL),
			chat.WithHistory(historyStore),
			chat.WithPersistence(persistence),
		)
		slog.Info("semantic cache enabled",
			"threshold", cfg.SemanticCacheThreshold, "ttl", cfg.SemanticCacheTTL.String())
	} else {
		slog.Info("semantic cache disabled")
	}

	chatHandler := apihandlers.NewChatHandler(chatOrchestrator)
	voiceHandler := apihandlers.NewVoiceHandler(cfg.SarvamAPIKey)
	apiKeyAuth := apimiddleware.NewAPIKeyAuth(repository)
	limiter := ratelimit.NewRedisLimiter(redisClient, int64(cfg.RateLimitPerMinute), 60)
	pasetoVerifier, err := auth.NewPasetoVerifier([]byte(cfg.PasetoKey), cfg.PASETOIssuer)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Admin authentication startup error: %v\n", err)
		os.Exit(1)
	}
	adminAuth := apimiddleware.NewAdminAuth(pasetoVerifier, repository, cfg.AuthCookieName, cfg.AdminAllowedOrigins)
	adminHandler := apihandlers.NewAdminHandler(repository)
	authService := auth.NewService(repository, pasetoVerifier, cfg.PASETOIssuer, cfg.PASETOTTL)
	loginLimiter := ratelimit.NewRedisLimiter(redisClient, int64(cfg.LoginLimitPerMinute), 60)
	authHandler := apihandlers.NewAuthHandler(
		authService,
		pasetoVerifier,
		loginLimiter,
		cfg.AuthCookieName,
		cfg.AuthCookieSecure,
		int(cfg.PASETOTTL/time.Second),
		cfg.PublicSignupEnabled,
		authService,
	)
	router := apihttp.NewRouter(
		chatHandler,
		voiceHandler,
		apiKeyAuth,
		limiter,
		adminAuth,
		adminHandler,
		authHandler,
		cfg.AdminAllowedOrigins,
	)

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadTimeout:       cfg.APIRequestTimeout,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      cfg.APIRequestTimeout,
		IdleTimeout:       60 * time.Second,
	}
	fmt.Printf("Support Bot API listening on %s with %s provider\n", cfg.HTTPAddr, cfg.LLMProvider)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			fmt.Fprintf(os.Stderr, "API server shutdown error: %v\n", err)
		}
	}()
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "API server error: %v\n", err)
		os.Exit(1)
	}
}
