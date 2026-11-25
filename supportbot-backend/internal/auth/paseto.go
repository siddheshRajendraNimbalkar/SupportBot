package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	paseto "github.com/o1egl/paseto/v2"
)

type AdminClaims struct {
	TenantID string `json:"tenant_id"`
	Subject  string `json:"sub,omitempty"`
	Expires  int64  `json:"exp"`
	IssuedAt int64  `json:"iat"`
	JTI      string `json:"jti"`
}

type PasetoVerifier struct {
	symmetricKey []byte
	issuer       string
}

func NewPasetoVerifier(key []byte, issuer ...string) (*PasetoVerifier, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("PASETO_KEY must be 32 bytes")
	}
	expectedIssuer := ""
	if len(issuer) > 0 {
		expectedIssuer = strings.TrimSpace(issuer[0])
	}
	return &PasetoVerifier{symmetricKey: key, issuer: expectedIssuer}, nil
}

func (v *PasetoVerifier) Verify(token string) (AdminClaims, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return AdminClaims{}, fmt.Errorf("missing bearer token")
	}
	var payload paseto.JSONToken
	err := paseto.NewV2().Decrypt(token, v.symmetricKey, &payload, nil)
	if err != nil {
		return AdminClaims{}, fmt.Errorf("invalid bearer token")
	}
	var tenantID string
	if err := payload.Get("tenant_id", &tenantID); err != nil || tenantID == "" {
		return AdminClaims{}, fmt.Errorf("bearer token tenant claim is missing")
	}
	if err := payload.Validate(paseto.ValidAt(time.Now())); err != nil {
		return AdminClaims{}, fmt.Errorf("bearer token is expired")
	}
	if v.issuer != "" && payload.Issuer != v.issuer {
		return AdminClaims{}, fmt.Errorf("bearer token issuer is invalid")
	}
	if strings.TrimSpace(payload.Subject) == "" {
		return AdminClaims{}, fmt.Errorf("bearer token subject claim is missing")
	}
	var jti string
	if err := payload.Get("jti", &jti); err != nil || jti == "" {
		return AdminClaims{}, fmt.Errorf("bearer token identifier claim is missing")
	}
	return AdminClaims{
		TenantID: tenantID,
		Subject:  payload.Subject,
		Expires:  payload.Expiration.Unix(),
		IssuedAt: payload.IssuedAt.Unix(),
		JTI:      jti,
	}, nil
}

func (v *PasetoVerifier) Issue(userID, tenantID, issuer string, lifetime time.Duration) (string, AdminClaims, error) {
	if lifetime <= 0 {
		return "", AdminClaims{}, fmt.Errorf("PASETO lifetime must be positive")
	}
	jtiBytes := make([]byte, 16)
	if _, err := rand.Read(jtiBytes); err != nil {
		return "", AdminClaims{}, fmt.Errorf("generate token identifier")
	}
	jti := hex.EncodeToString(jtiBytes)
	now := time.Now().UTC()
	exp := now.Add(lifetime)
	payload := paseto.JSONToken{
		Subject:    userID,
		Issuer:     issuer,
		IssuedAt:   now,
		Expiration: exp,
		Jti:        jti,
	}
	payload.Set("tenant_id", tenantID)
	token, err := paseto.NewV2().Encrypt(v.symmetricKey, &payload, nil)
	if err != nil {
		return "", AdminClaims{}, fmt.Errorf("issue PASETO token")
	}
	return token, AdminClaims{
		TenantID: tenantID,
		Subject:  userID,
		Expires:  exp.Unix(),
		IssuedAt: now.Unix(),
		JTI:      jti,
	}, nil
}
