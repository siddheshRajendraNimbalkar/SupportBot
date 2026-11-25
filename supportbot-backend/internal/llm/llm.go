// Package llm defines provider-neutral LLM and embedding operations.
package llm

import (
	"context"
	"fmt"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type StreamChunk struct {
	Content string
	Done    bool
	Err     error
}

type Provider interface {
	Embed(ctx context.Context, input string) ([]float32, error)
	Chat(ctx context.Context, messages []Message) (string, error)
	ChatStream(ctx context.Context, messages []Message) (<-chan StreamChunk, error)
}

type Config struct {
	Provider    string
	OllamaURL   string
	ChatModel   string
	EmbedModel  string
	HTTPTimeout time.Duration
}

func NewProvider(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case "ollama":
		return NewOllamaProvider(cfg.OllamaURL, cfg.ChatModel, cfg.EmbedModel, cfg.HTTPTimeout)
	default:
		return nil, fmt.Errorf("unsupported LLM provider %q", cfg.Provider)
	}
}
