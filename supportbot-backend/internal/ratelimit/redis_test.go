package ratelimit

import (
	"context"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestRedisLimiterUnavailableFailsClosed(t *testing.T) {
	limiter := NewRedisLimiter(nil, 30, 60)
	result, err := limiter.Allow(context.Background(), "safe-key-id")
	if err == nil {
		t.Fatal("expected Redis unavailable error")
	}
	if result.Allowed {
		t.Fatal("unavailable Redis limiter must fail closed")
	}
}

func TestRedisLimiterIntegration(t *testing.T) {
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("set TEST_REDIS_URL to run Redis limiter integration test")
	}
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(options)
	defer client.Close()
	ctx := context.Background()
	identifier := "test-" + t.Name()
	limiter := NewRedisLimiter(client, 2, 60)
	if err := client.Del(ctx, "supportbot:rate-limit:"+identifier).Err(); err != nil {
		t.Fatal(err)
	}
	first, err := limiter.Allow(ctx, identifier)
	if err != nil || !first.Allowed || first.Remaining != 1 {
		t.Fatalf("first result = %+v, err = %v", first, err)
	}
	second, err := limiter.Allow(ctx, identifier)
	if err != nil || !second.Allowed || second.Remaining != 0 {
		t.Fatalf("second result = %+v, err = %v", second, err)
	}
	third, err := limiter.Allow(ctx, identifier)
	if err != nil || third.Allowed || third.Remaining != 0 {
		t.Fatalf("third result = %+v, err = %v", third, err)
	}
}
