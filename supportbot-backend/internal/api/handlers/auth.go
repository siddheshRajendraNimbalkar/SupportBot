package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/nimbalkar/supportbot/internal/auth"
	"github.com/nimbalkar/supportbot/internal/ratelimit"
)

type AuthService interface {
	Login(ctx context.Context, username, password string) (auth.LoginResult, error)
	Me(ctx context.Context, claims auth.AdminClaims) (auth.LoginResult, error)
	Logout(ctx context.Context, claims auth.AdminClaims) error
	Signup(ctx context.Context, tenantName, username, password string) (auth.LoginResult, error)
}

type AuthHandler struct {
	service      AuthService
	verifier     *auth.PasetoVerifier
	limiter      *ratelimit.RedisLimiter
	cookieName   string
	cookieSecure bool
	ttlSeconds   int
	publicSignup bool
}

func NewAuthHandler(
	service *auth.Service,
	verifier *auth.PasetoVerifier,
	limiter *ratelimit.RedisLimiter,
	cookieName string,
	cookieSecure bool,
	ttlSeconds int,
	publicSignup bool,
	signupStore interface {
		Signup(ctx context.Context, tenantName, username, password string) (auth.LoginResult, error)
	},
) *AuthHandler {
	_ = signupStore
	return &AuthHandler{
		service:      service,
		verifier:     verifier,
		limiter:      limiter,
		cookieName:   cookieName,
		cookieSecure: cookieSecure,
		ttlSeconds:   ttlSeconds,
		publicSignup: publicSignup,
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var request loginRequest
	if err := c.ShouldBindJSON(&request); err != nil ||
		strings.TrimSpace(request.Username) == "" ||
		len(request.Password) < 12 {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	username, _ := auth.NormalizeUsername(request.Username)
	identifier := auth.HashAPIKey(username)
	if h.limiter != nil {
		result, err := h.limiter.Allow(c.Request.Context(), "login:"+identifier)
		if err != nil || !result.Allowed {
			if err == nil {
				c.Header("Retry-After", rateLimitRetryAfter(result.RetryAfter))
			}
			writeChatError(c, http.StatusTooManyRequests, "rate_limited", "Too many login attempts.")
			return
		}
	}
	result, err := h.service.Login(c.Request.Context(), request.Username, request.Password)
	if err != nil {
		slog.Warn("admin login failed",
			"type", "authentication",
			"request_id", c.GetHeader("X-Request-ID"),
			"status", "invalid_credentials",
		)
		writeChatError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	slog.Info("admin login succeeded",
		"type", "authentication",
		"request_id", c.GetHeader("X-Request-ID"),
		"tenant_id", result.TenantID,
	)
	h.setSessionCookie(c, result.Token)
	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":        result.UserID,
			"username":  result.Username,
			"tenant_id": result.TenantID,
		},
		"token":      result.Token,
		"expires_at": result.ExpiresAt,
	})
}

type signupRequest struct {
	TenantName string `json:"tenant_name"`
	Username   string `json:"username"`
	Password   string `json:"password"`
}

func (h *AuthHandler) Signup(c *gin.Context) {
	if !h.publicSignup {
		writeChatError(c, http.StatusForbidden, "forbidden", "Public signup is not enabled.")
		return
	}
	var request signupRequest
	if err := c.ShouldBindJSON(&request); err != nil ||
		strings.TrimSpace(request.TenantName) == "" ||
		len(strings.TrimSpace(request.TenantName)) > 120 ||
		len(request.Password) < 12 {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	username, err := auth.NormalizeUsername(request.Username)
	if err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if h.limiter != nil {
		result, err := h.limiter.Allow(c.Request.Context(), "signup:"+auth.HashAPIKey(username))
		if err != nil || !result.Allowed {
			writeChatError(c, http.StatusTooManyRequests, "rate_limited", "Too many signup attempts.")
			return
		}
	}
	result, err := h.service.Signup(c.Request.Context(), request.TenantName, request.Username, request.Password)
	if err != nil {
		slog.Warn("admin signup failed",
			"type", "authentication",
			"request_id", c.GetHeader("X-Request-ID"),
		)
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The account could not be created.")
		return
	}
	slog.Info("admin signup succeeded",
		"type", "authentication",
		"request_id", c.GetHeader("X-Request-ID"),
		"tenant_id", result.TenantID,
	)
	h.setSessionCookie(c, result.Token)
	c.JSON(http.StatusCreated, gin.H{
		"user": gin.H{
			"id":        result.UserID,
			"username":  result.Username,
			"tenant_id": result.TenantID,
		},
		"token":      result.Token,
		"expires_at": result.ExpiresAt,
	})
}

func (h *AuthHandler) Me(c *gin.Context) {
	claims, ok := h.claimsFromRequest(c)
	if !ok {
		writeChatError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	result, err := h.service.Me(c.Request.Context(), claims)
	if err != nil {
		writeChatError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":        result.UserID,
			"username":  result.Username,
			"tenant_id": result.TenantID,
		},
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	claims, ok := h.claimsFromRequest(c)
	if !ok {
		writeChatError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if err := h.service.Logout(c.Request.Context(), claims); err != nil {
		writeChatError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	slog.Info("admin logout succeeded",
		"type", "authentication",
		"request_id", c.GetHeader("X-Request-ID"),
		"tenant_id", claims.TenantID,
	)
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) setSessionCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   h.ttlSeconds,
	})
}

func (h *AuthHandler) claimsFromRequest(c *gin.Context) (auth.AdminClaims, bool) {
	token := ""
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	} else if h.cookieName != "" {
		if cookie, err := c.Cookie(h.cookieName); err == nil {
			token = cookie
		}
	}
	if token == "" {
		return auth.AdminClaims{}, false
	}
	claims, err := h.verifier.Verify(token)
	if err != nil {
		return auth.AdminClaims{}, false
	}
	return claims, true
}

func rateLimitRetryAfter(seconds int64) string {
	if seconds < 1 {
		seconds = 1
	}
	return fmt.Sprintf("%d", seconds)
}
