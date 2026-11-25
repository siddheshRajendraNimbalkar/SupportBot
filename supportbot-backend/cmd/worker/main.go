package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/nimbalkar/supportbot/internal/config"
	"github.com/nimbalkar/supportbot/internal/ingest"
	"github.com/nimbalkar/supportbot/internal/llm"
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
	worker := ingest.NewWorker(repository, provider, cfg.EmbeddingDimensions)
	_, documentPrefix := llm.EmbedPrefixes(cfg.EmbedModel)
	worker.SetDocumentPrefix(documentPrefix)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Printf("Support Bot worker configuration loaded with %s provider\n", cfg.LLMProvider)
	if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "worker error: %v\n", err)
		os.Exit(1)
	}
}
