package ratelimit

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

type RedisLimiter struct {
	client        *redis.Client
	limit         int64
	windowSeconds int64
}

type Result struct {
	Allowed    bool
	Remaining  int64
	RetryAfter int64
}

const fixedWindowScript = `
local current = redis.call("INCR", KEYS[1])
if current == 1 then
  redis.call("EXPIRE", KEYS[1], ARGV[2])
end
local ttl = redis.call("TTL", KEYS[1])
if current > tonumber(ARGV[1]) then
  return {0, 0, ttl}
end
return {1, tonumber(ARGV[1]) - current, ttl}
`

func NewRedisLimiter(client *redis.Client, limit int64, windowSeconds int64) *RedisLimiter {
	if windowSeconds < 1 {
		windowSeconds = 60
	}
	return &RedisLimiter{client: client, limit: limit, windowSeconds: windowSeconds}
}

func (l *RedisLimiter) Allow(ctx context.Context, identifier string) (Result, error) {
	if l.client == nil {
		return Result{}, fmt.Errorf("Redis limiter is not configured")
	}
	values, err := l.client.Eval(ctx, fixedWindowScript, []string{"supportbot:rate-limit:" + identifier}, l.limit, l.windowSeconds).Int64Slice()
	if err != nil {
		return Result{}, fmt.Errorf("check Redis rate limit: %w", err)
	}
	if len(values) != 3 {
		return Result{}, fmt.Errorf("invalid Redis rate-limit response")
	}
	return Result{
		Allowed:    values[0] == 1,
		Remaining:  values[1],
		RetryAfter: values[2],
	}, nil
}
