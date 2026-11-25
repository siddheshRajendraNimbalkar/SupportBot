package ratelimit

import "context"

type Limiter interface {
	Allow(ctx context.Context, identifier string) (Result, error)
}
