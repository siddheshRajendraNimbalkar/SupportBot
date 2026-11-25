package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/nimbalkar/supportbot/internal/auth"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

type APIKeyStore interface {
	GetAPIKeyByHash(ctx context.Context, keyHash string) (generated.ApiKey, error)
}

type AuthenticatedKey struct {
	ID    string
	BotID string
}

type APIKeyAuth struct {
	keys APIKeyStore
}

type AdminAuth struct {
	verifier interface {
		Verify(token string) (auth.AdminClaims, error)
	}
	revoker interface {
		IsTokenRevoked(ctx context.Context, jti string) (bool, error)
	}
	cookieName     string
	allowedOrigins []string
}

func NewAdminAuth(verifier interface {
	Verify(token string) (auth.AdminClaims, error)
}, revoker interface {
	IsTokenRevoked(ctx context.Context, jti string) (bool, error)
}, cookieName string, allowedOrigins []string) *AdminAuth {
	return &AdminAuth{
		verifier:       verifier,
		revoker:        revoker,
		cookieName:     cookieName,
		allowedOrigins: allowedOrigins,
	}
}

func (a *AdminAuth) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		const prefix = "Bearer "
		token := ""
		usedCookie := false
		if strings.HasPrefix(header, prefix) {
			token = strings.TrimSpace(strings.TrimPrefix(header, prefix))
		} else if a.cookieName != "" {
			if cookie, err := c.Cookie(a.cookieName); err == nil {
				token = cookie
				usedCookie = true
			}
		}
		if token == "" {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}
		if usedCookie {
			origin := strings.TrimSpace(c.GetHeader("Origin"))
			if origin != "" && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
				allowed := false
				for _, configured := range a.allowedOrigins {
					if strings.TrimRight(configured, "/") == strings.TrimRight(origin, "/") {
						allowed = true
						break
					}
				}
				if !allowed {
					writeError(c, http.StatusForbidden, "forbidden", "The request origin is not allowed.")
					return
				}
			}
		}
		claims, err := a.verifier.Verify(token)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}
		if _, err := uuid.Parse(claims.TenantID); err != nil {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}
		if a.revoker != nil {
			revoked, err := a.revoker.IsTokenRevoked(c.Request.Context(), claims.JTI)
			if err != nil || revoked {
				writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
				return
			}
		}
		c.Set("tenant_id", claims.TenantID)
		c.Set("admin_subject", claims.Subject)
		c.Next()
	}
}

func NewAPIKeyAuth(keys APIKeyStore) *APIKeyAuth {
	return &APIKeyAuth{keys: keys}
}

func writeError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func (a *APIKeyAuth) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		botIDText := c.Param("bot_id")
		if _, err := uuid.Parse(botIDText); err != nil {
			writeError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
			return
		}

		rawKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
		if rawKey == "" {
			if c.Request.Method == http.MethodOptions {
				c.Header("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
				c.Header("Access-Control-Allow-Methods", "POST, OPTIONS")
				c.Status(http.StatusNoContent)
				c.Abort()
				return
			}
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}
		computedHash := auth.HashAPIKey(rawKey)
		key, err := a.keys.GetAPIKeyByHash(c.Request.Context(), computedHash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
				return
			}
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}
		if !auth.ConstantTimeEqual(computedHash, key.KeyHash) || key.RevokedAt.Valid {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}
		keyBotID := uuid.UUID(key.BotID.Bytes).String()
		if !key.BotID.Valid || keyBotID != botIDText {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}

		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin != "" {
			allowed := false
			for _, configuredOrigin := range key.AllowedOrigins {
				if configuredOrigin == origin {
					allowed = true
					break
				}
			}
			if !allowed {
				writeError(c, http.StatusForbidden, "origin_not_allowed", "The request origin is not allowed.")
				return
			}
		}

		if origin != "" {
			c.Header("Access-Control-Allow-Origin", origin)
		}
		c.Header("Vary", "Origin")
		c.Header("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
		c.Header("Access-Control-Allow-Methods", "POST, OPTIONS")
		c.Set("authenticated_key", AuthenticatedKey{
			ID:    computedHash,
			BotID: botIDText,
		})
		c.Next()
	}
}
