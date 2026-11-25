package config

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		LLMProvider:         "ollama",
		OllamaURL:           "http://ollama:11434",
		ChatModel:           "qwen3:1.7b",
		EmbedModel:          "nomic-embed-text",
		EmbeddingDimensions: 768,
		OllamaTimeout:       time.Minute,
		PasetoKey:           "0123456789abcdef0123456789abcdef",
		PASETOTTL:           time.Hour,
		AuthCookieName:      "supportbot_admin_session",
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Config)
		want   string
	}{
		{name: "missing provider", change: func(c *Config) { c.LLMProvider = "" }, want: "LLM_PROVIDER"},
		{name: "unsupported provider", change: func(c *Config) { c.LLMProvider = "openai" }, want: "unsupported"},
		{name: "missing URL", change: func(c *Config) { c.OllamaURL = "" }, want: "OLLAMA_URL"},
		{name: "missing chat", change: func(c *Config) { c.ChatModel = "" }, want: "CHAT_MODEL"},
		{name: "missing embed", change: func(c *Config) { c.EmbedModel = "" }, want: "EMBED_MODEL"},
		{name: "invalid dimensions", change: func(c *Config) { c.EmbeddingDimensions = 0 }, want: "EMBEDDING_DIMENSIONS"},
		{name: "invalid timeout", change: func(c *Config) { c.OllamaTimeout = 0 }, want: "OLLAMA_TIMEOUT"},
		{name: "cache threshold zero", change: func(c *Config) { c.SemanticCacheEnabled, c.SemanticCacheThreshold = true, 0 }, want: "SEMANTIC_CACHE_THRESHOLD"},
		{name: "cache threshold above one", change: func(c *Config) { c.SemanticCacheEnabled, c.SemanticCacheThreshold = true, 1.2 }, want: "SEMANTIC_CACHE_THRESHOLD"},
		{name: "cache threshold NaN", change: func(c *Config) { c.SemanticCacheEnabled, c.SemanticCacheThreshold = true, math.NaN() }, want: "SEMANTIC_CACHE_THRESHOLD"},
		{name: "cache negative ttl", change: func(c *Config) {
			c.SemanticCacheEnabled, c.SemanticCacheThreshold, c.SemanticCacheTTL = true, 0.8, -time.Second
		}, want: "SEMANTIC_CACHE_TTL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.change(&cfg)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestValidConfig(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDisabledCacheIgnoresInvalidSettings(t *testing.T) {
	cfg := validConfig()
	cfg.SemanticCacheEnabled = false
	cfg.SemanticCacheThreshold = 5
	if err := cfg.Validate(); err != nil {
		t.Fatalf("a disabled cache must not fail validation: %v", err)
	}
}

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("LLM_PROVIDER", "ollama")
	t.Setenv("OLLAMA_URL", "http://ollama:11434")
	t.Setenv("CHAT_MODEL", "qwen3:1.7b")
	t.Setenv("EMBED_MODEL", "nomic-embed-text")
	t.Setenv("PASETO_KEY", "0123456789abcdef0123456789abcdef")
	for _, key := range []string{"SEMANTIC_CACHE_ENABLED", "SEMANTIC_CACHE_THRESHOLD", "SEMANTIC_CACHE_TTL"} {
		// t.Setenv registers restoration of the original value; Unsetenv then
		// guarantees the variable is absent for the default-value assertions.
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}
}

func TestLoadSemanticCacheDefaults(t *testing.T) {
	setRequiredEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.SemanticCacheEnabled || cfg.SemanticCacheThreshold != 0.80 || cfg.SemanticCacheTTL != 24*time.Hour {
		t.Fatalf("defaults = %v / %v / %v", cfg.SemanticCacheEnabled, cfg.SemanticCacheThreshold, cfg.SemanticCacheTTL)
	}
}

func TestLoadSemanticCacheFromEnvironment(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SEMANTIC_CACHE_ENABLED", "false")
	t.Setenv("SEMANTIC_CACHE_THRESHOLD", "0.92")
	t.Setenv("SEMANTIC_CACHE_TTL", "90m")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SemanticCacheEnabled || cfg.SemanticCacheThreshold != 0.92 || cfg.SemanticCacheTTL != 90*time.Minute {
		t.Fatalf("loaded = %v / %v / %v", cfg.SemanticCacheEnabled, cfg.SemanticCacheThreshold, cfg.SemanticCacheTTL)
	}
}

func TestLoadSemanticCacheRejectsBadValues(t *testing.T) {
	tests := []struct{ key, value, want string }{
		{"SEMANTIC_CACHE_ENABLED", "maybe", "SEMANTIC_CACHE_ENABLED"},
		{"SEMANTIC_CACHE_THRESHOLD", "high", "SEMANTIC_CACHE_THRESHOLD"},
		{"SEMANTIC_CACHE_THRESHOLD", "0", "SEMANTIC_CACHE_THRESHOLD"},
		{"SEMANTIC_CACHE_THRESHOLD", "1.5", "SEMANTIC_CACHE_THRESHOLD"},
		{"SEMANTIC_CACHE_TTL", "tomorrow", "SEMANTIC_CACHE_TTL"},
		{"SEMANTIC_CACHE_TTL", "-1h", "SEMANTIC_CACHE_TTL"},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv(tt.key, tt.value)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
}
