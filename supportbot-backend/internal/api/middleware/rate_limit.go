package middleware

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nimbalkar/supportbot/internal/ratelimit"
)

func RateLimitMiddleware(limiter *ratelimit.RedisLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, exists := c.Get("authenticated_key")
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "unauthorized", "message": "Authentication is required."}})
			return
		}
		authenticatedKey := key.(AuthenticatedKey)
		result, err := limiter.Allow(c.Request.Context(), authenticatedKey.ID)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "service_unavailable", "message": "The service is temporarily unavailable."}})
			return
		}
		c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", max64(result.Remaining, 0)))
		if !result.Allowed {
			c.Header("Retry-After", fmt.Sprintf("%d", max64(result.RetryAfter, 1)))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "rate_limited", "message": "Too many requests."}})
			return
		}
		c.Next()
	}
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
