-- name: GetUserByUsername :one
SELECT id, tenant_id, username, password_hash, status, created_at, updated_at
FROM users
WHERE username = $1;

-- name: GetUserByID :one
SELECT id, tenant_id, username, password_hash, status, created_at, updated_at
FROM users
WHERE id = $1;

-- name: CreateUser :one
INSERT INTO users (tenant_id, username, password_hash, status)
VALUES ($1, $2, $3, $4)
RETURNING id, tenant_id, username, password_hash, status, created_at, updated_at;

-- name: RevokeToken :exec
INSERT INTO revoked_tokens (jti, user_id, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (jti) DO NOTHING;

-- name: IsTokenRevoked :one
SELECT EXISTS (
    SELECT 1 FROM revoked_tokens
    WHERE jti = $1
) AS revoked;
