package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nimbalkar/supportbot/internal/auth"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

type mockAPIKeyStore struct {
	key generated.ApiKey
	err error
}

func (m mockAPIKeyStore) GetAPIKeyByHash(context.Context, string) (generated.ApiKey, error) {
	return m.key, m.err
}

func testAPIKey(keyHash string, botID uuid.UUID, revoked bool, origins []string) generated.ApiKey {
	revokedAt := pgtype.Timestamptz{}
	if revoked {
		revokedAt.Valid = true
	}
	return generated.ApiKey{
		BotID:          pgtype.UUID{Bytes: [16]byte(botID), Valid: true},
		KeyHash:        keyHash,
		RevokedAt:      revokedAt,
		AllowedOrigins: origins,
	}
}

func TestMissingAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/test/:bot_id", NewAPIKeyAuth(mockAPIKeyStore{}).Middleware(), func(c *gin.Context) { c.Status(200) })
	request := httptest.NewRequest(http.MethodGet, "/test/00000000-0000-0000-0000-000000000001", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestAllowedOriginAndBot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	botID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	rawKey := "test-api-key"
	key := testAPIKey(auth.HashAPIKey(rawKey), botID, false, []string{"https://app.example.com"})
	router := gin.New()
	router.GET("/test/:bot_id", NewAPIKeyAuth(mockAPIKeyStore{key: key}).Middleware(), func(c *gin.Context) { c.Status(200) })
	request := httptest.NewRequest(http.MethodGet, "/test/"+botID.String(), nil)
	request.Header.Set("X-API-Key", rawKey)
	request.Header.Set("Origin", "https://app.example.com")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestDisallowedOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	botID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	rawKey := "test-api-key"
	key := testAPIKey(auth.HashAPIKey(rawKey), botID, false, []string{"https://app.example.com"})
	router := gin.New()
	router.GET("/test/:bot_id", NewAPIKeyAuth(mockAPIKeyStore{key: key}).Middleware(), func(c *gin.Context) { c.Status(200) })
	request := httptest.NewRequest(http.MethodGet, "/test/"+botID.String(), nil)
	request.Header.Set("X-API-Key", rawKey)
	request.Header.Set("Origin", "https://evil.example")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRevokedAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	botID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	rawKey := "test-api-key"
	key := testAPIKey(auth.HashAPIKey(rawKey), botID, true, nil)
	router := gin.New()
	router.GET("/test/:bot_id", NewAPIKeyAuth(mockAPIKeyStore{key: key}).Middleware(), func(c *gin.Context) { c.Status(200) })
	request := httptest.NewRequest(http.MethodGet, "/test/"+botID.String(), nil)
	request.Header.Set("X-API-Key", rawKey)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestInvalidAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/test/:bot_id", NewAPIKeyAuth(mockAPIKeyStore{err: pgx.ErrNoRows}).Middleware(), func(c *gin.Context) { c.Status(200) })
	request := httptest.NewRequest(http.MethodGet, "/test/00000000-0000-0000-0000-000000000001", nil)
	request.Header.Set("X-API-Key", "bad-key")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestAPIKeyBelongsToDifferentBot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keyBotID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	requestBotID := "00000000-0000-0000-0000-000000000001"
	rawKey := "test-api-key"
	key := testAPIKey(auth.HashAPIKey(rawKey), keyBotID, false, nil)
	router := gin.New()
	router.GET("/test/:bot_id", NewAPIKeyAuth(mockAPIKeyStore{key: key}).Middleware(), func(c *gin.Context) { c.Status(200) })
	request := httptest.NewRequest(http.MethodGet, "/test/"+requestBotID, nil)
	request.Header.Set("X-API-Key", rawKey)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestOptionsPreflight(t *testing.T) {
	gin.SetMode(gin.TestMode)
	botID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	rawKey := "test-api-key"
	key := testAPIKey(auth.HashAPIKey(rawKey), botID, false, []string{"https://app.example.com"})
	router := gin.New()
	router.OPTIONS("/test/:bot_id", NewAPIKeyAuth(mockAPIKeyStore{key: key}).Middleware(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	request := httptest.NewRequest(http.MethodOptions, "/test/"+botID.String(), nil)
	request.Header.Set("X-API-Key", rawKey)
	request.Header.Set("Origin", "https://app.example.com")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
}

type mockAdminVerifier struct {
	claims auth.AdminClaims
	err    error
}

func (m mockAdminVerifier) Verify(string) (auth.AdminClaims, error) {
	return m.claims, m.err
}

func TestMissingAdminBearerToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/admin", NewAdminAuth(mockAdminVerifier{err: errors.New("missing")}, nil, "", nil).Middleware(), func(c *gin.Context) { c.Status(200) })
	request := httptest.NewRequest(http.MethodGet, "/admin", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestValidAdminBearerToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	verifier := mockAdminVerifier{claims: auth.AdminClaims{TenantID: "00000000-0000-0000-0000-000000000001"}}
	router.GET("/admin", NewAdminAuth(verifier, nil, "", nil).Middleware(), func(c *gin.Context) {
		if c.GetString("tenant_id") == "" {
			c.Status(http.StatusForbidden)
			return
		}
		c.Status(http.StatusOK)
	})
	request := httptest.NewRequest(http.MethodGet, "/admin", nil)
	request.Header.Set("Authorization", "Bearer test-token")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
}
