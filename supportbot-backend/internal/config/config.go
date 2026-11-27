package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nimbalkar/supportbot/internal/llm"
)

type Config struct {
	AppEnv              string
	HTTPAddr            string
	DatabaseURL         string
	RedisURL            string
	LLMProvider         string
	OllamaURL           string
	ChatModel           string
	EmbedModel          string
	EmbeddingDimensions int
	OllamaTimeout       time.Duration
	PasetoKey           string
	RateLimitPerMinute  int
	APIRequestTimeout   time.Duration
	PASETOTTL           time.Duration
	PASETOIssuer        string
	AuthCookieSecure    bool
	AuthCookieName      string
	AdminAllowedOrigins []string
	LoginLimitPerMinute int
	PublicSignupEnabled bool

	// Semantic query cache. A cached answer is reused when the new question's
	// cosine similarity to a cached one is at least SemanticCacheThreshold and
	// the entry is younger than SemanticCacheTTL (zero disables expiry).
	SemanticCacheEnabled   bool
	SemanticCacheThreshold float64
	SemanticCacheTTL       time.Duration
	SarvamAPIKey           string
}

func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if key != "" {
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, value)
			}
		}
	}
	return scanner.Err()
}

func Load() (Config, error) {
	_ = loadDotEnv(".env")
	_ = loadDotEnv("../supportbot-backend/.env")
	_ = loadDotEnv("./supportbot-backend/.env")
	cfg := Config{
		AppEnv:              strings.TrimSpace(os.Getenv("APP_ENV")),
		HTTPAddr:            strings.TrimSpace(os.Getenv("HTTP_ADDR")),
		DatabaseURL:         strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RedisURL:            strings.TrimSpace(os.Getenv("REDIS_URL")),
		LLMProvider:         strings.ToLower(strings.TrimSpace(os.Getenv("LLM_PROVIDER"))),
		OllamaURL:           strings.TrimSpace(os.Getenv("OLLAMA_URL")),
		ChatModel:           strings.TrimSpace(os.Getenv("CHAT_MODEL")),
		EmbedModel:          strings.TrimSpace(os.Getenv("EMBED_MODEL")),
		PasetoKey:           strings.TrimSpace(os.Getenv("PASETO_KEY")),
		SarvamAPIKey:        strings.TrimSpace(os.Getenv("SARVAM_API_KEY")),
		OllamaTimeout:       60 * time.Second,
		EmbeddingDimensions: 768,
		RateLimitPerMinute:  30,
		APIRequestTimeout:   120 * time.Second,
		PASETOTTL:           8 * time.Hour,
		PASETOIssuer:        "supportbot-admin",
		AuthCookieSecure:    strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production"),
		AuthCookieName:      "supportbot_admin_session",
		LoginLimitPerMinute: 10,
		PublicSignupEnabled: false,

		SemanticCacheEnabled:   true,
		SemanticCacheThreshold: 0.80,
		SemanticCacheTTL:       0,
	}
	if value := strings.TrimSpace(os.Getenv("EMBEDDING_DIMENSIONS")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil {
			return Config{}, fmt.Errorf("EMBEDDING_DIMENSIONS must be a positive integer")
		}
		cfg.EmbeddingDimensions = n
	}
	if value := strings.TrimSpace(os.Getenv("OLLAMA_TIMEOUT")); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil {
			return Config{}, fmt.Errorf("OLLAMA_TIMEOUT must be a valid duration: %w", err)
		}
		cfg.OllamaTimeout = timeout
	}
	if value := strings.TrimSpace(os.Getenv("RATE_LIMIT_PER_MIN")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil {
			return Config{}, fmt.Errorf("RATE_LIMIT_PER_MIN must be a positive integer")
		}
		cfg.RateLimitPerMinute = n
	}
	if value := strings.TrimSpace(os.Getenv("API_REQUEST_TIMEOUT")); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil {
			return Config{}, fmt.Errorf("API_REQUEST_TIMEOUT must be a valid duration: %w", err)
		}
		cfg.APIRequestTimeout = timeout
	}
	if value := strings.TrimSpace(os.Getenv("PASETO_TTL")); value != "" {
		ttl, err := time.ParseDuration(value)
		if err != nil || ttl <= 0 {
			return Config{}, fmt.Errorf("PASETO_TTL must be a positive duration")
		}
		cfg.PASETOTTL = ttl
	}
	if value := strings.TrimSpace(os.Getenv("PASETO_ISSUER")); value != "" {
		cfg.PASETOIssuer = value
	}
	if value := strings.TrimSpace(os.Getenv("AUTH_COOKIE_SECURE")); value != "" {
		secure, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("AUTH_COOKIE_SECURE must be true or false")
		}
		cfg.AuthCookieSecure = secure
	}
	if value := strings.TrimSpace(os.Getenv("AUTH_COOKIE_NAME")); value != "" {
		cfg.AuthCookieName = value
	}
	if value := strings.TrimSpace(os.Getenv("LOGIN_LIMIT_PER_MIN")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("LOGIN_LIMIT_PER_MIN must be a positive integer")
		}
		cfg.LoginLimitPerMinute = n
	}
	if value := strings.TrimSpace(os.Getenv("PUBLIC_SIGNUP_ENABLED")); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("PUBLIC_SIGNUP_ENABLED must be true or false")
		}
		cfg.PublicSignupEnabled = enabled
	}
	if value := strings.TrimSpace(os.Getenv("SEMANTIC_CACHE_ENABLED")); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("SEMANTIC_CACHE_ENABLED must be true or false")
		}
		cfg.SemanticCacheEnabled = enabled
	}
	if value := strings.TrimSpace(os.Getenv("SEMANTIC_CACHE_THRESHOLD")); value != "" {
		threshold, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return Config{}, fmt.Errorf("SEMANTIC_CACHE_THRESHOLD must be a number greater than 0 and at most 1")
		}
		cfg.SemanticCacheThreshold = threshold
	}
	if value := strings.TrimSpace(os.Getenv("SEMANTIC_CACHE_TTL")); value != "" {
		ttl, err := time.ParseDuration(value)
		if err != nil {
			return Config{}, fmt.Errorf("SEMANTIC_CACHE_TTL must be a valid duration: %w", err)
		}
		cfg.SemanticCacheTTL = ttl
	}
	if value := strings.TrimSpace(os.Getenv("ADMIN_ALLOWED_ORIGINS")); value != "" {
		for _, origin := range strings.Split(value, ",") {
			origin = strings.TrimSpace(origin)
			if origin != "" {
				cfg.AdminAllowedOrigins = append(cfg.AdminAllowedOrigins, origin)
			}
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.LLMProvider == "" {
		return fmt.Errorf("LLM_PROVIDER is required")
	}
	if c.LLMProvider != "ollama" {
		return fmt.Errorf("unsupported LLM_PROVIDER %q", c.LLMProvider)
	}
	if c.OllamaURL == "" {
		return fmt.Errorf("OLLAMA_URL is required")
	}
	if c.ChatModel == "" {
		return fmt.Errorf("CHAT_MODEL is required")
	}
	if c.EmbedModel == "" {
		return fmt.Errorf("EMBED_MODEL is required")
	}
	if c.EmbeddingDimensions <= 0 {
		return fmt.Errorf("EMBEDDING_DIMENSIONS must be greater than zero")
	}
	if c.OllamaTimeout <= 0 {
		return fmt.Errorf("OLLAMA_TIMEOUT must be greater than zero")
	}
	if len([]byte(c.PasetoKey)) != 32 {
		return fmt.Errorf("PASETO_KEY must be exactly 32 bytes")
	}
	if c.PASETOTTL <= 0 {
		return fmt.Errorf("PASETO_TTL must be greater than zero")
	}
	if c.AuthCookieName == "" {
		return fmt.Errorf("AUTH_COOKIE_NAME is required")
	}
	if c.SemanticCacheEnabled {
		// NaN fails both comparisons, so it is rejected too.
		if !(c.SemanticCacheThreshold > 0 && c.SemanticCacheThreshold <= 1) {
			return fmt.Errorf("SEMANTIC_CACHE_THRESHOLD must be greater than 0 and at most 1")
		}
		if c.SemanticCacheTTL < 0 {
			return fmt.Errorf("SEMANTIC_CACHE_TTL must not be negative")
		}
	}
	return nil
}

func (c Config) NewLLMProvider() (llm.Provider, error) {
	return llm.NewProvider(llm.Config{
		Provider:    c.LLMProvider,
		OllamaURL:   c.OllamaURL,
		ChatModel:   c.ChatModel,
		EmbedModel:  c.EmbedModel,
		HTTPTimeout: c.OllamaTimeout,
	})
}
