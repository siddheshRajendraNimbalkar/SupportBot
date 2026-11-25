package auth

import (
	"testing"
	"time"

	paseto "github.com/o1egl/paseto/v2"
)

func TestPasetoVerifierValidToken(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	verifier, err := NewPasetoVerifier(key)
	if err != nil {
		t.Fatal(err)
	}
	payload := paseto.JSONToken{}
	payload.Subject = "admin-1"
	payload.Jti = "test-jti"
	payload.Expiration = time.Now().Add(time.Hour)
	payload.Set("tenant_id", "00000000-0000-0000-0000-000000000001")
	token, err := paseto.NewV2().Encrypt(key, &payload, nil)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := verifier.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.TenantID != "00000000-0000-0000-0000-000000000001" {
		t.Fatalf("unexpected tenant: %s", claims.TenantID)
	}
}

func TestPasetoVerifierExpiredToken(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	verifier, err := NewPasetoVerifier(key)
	if err != nil {
		t.Fatal(err)
	}
	payload := paseto.JSONToken{}
	payload.Subject = "admin-1"
	payload.Jti = "test-jti"
	payload.Expiration = time.Now().Add(-time.Hour)
	payload.Set("tenant_id", "00000000-0000-0000-0000-000000000001")
	token, err := paseto.NewV2().Encrypt(key, &payload, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(token); err == nil {
		t.Fatal("expected expired token error")
	}
}

func TestPasetoVerifierMissingTenant(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	verifier, err := NewPasetoVerifier(key)
	if err != nil {
		t.Fatal(err)
	}
	payload := paseto.JSONToken{Subject: "admin-1", Jti: "test-jti", Expiration: time.Now().Add(time.Hour)}
	token, err := paseto.NewV2().Encrypt(key, &payload, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(token); err == nil {
		t.Fatal("expected missing tenant error")
	}
}
