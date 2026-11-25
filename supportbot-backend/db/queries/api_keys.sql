-- name: CreateAPIKey :one
INSERT INTO api_keys (bot_id, key_hash, key_prefix, label, allowed_origins)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, bot_id, key_hash, key_prefix, label, allowed_origins, created_at, revoked_at;

-- name: GetAPIKeyByHash :one
SELECT id, bot_id, key_hash, key_prefix, label, allowed_origins, created_at, revoked_at
FROM api_keys
WHERE key_hash = $1;

-- name: ListAPIKeysByBot :many
SELECT id, bot_id, key_hash, key_prefix, label, allowed_origins, created_at, revoked_at
FROM api_keys
WHERE bot_id = $1
ORDER BY created_at DESC;

-- name: RevokeAPIKey :one
UPDATE api_keys
SET revoked_at = NOW()
WHERE id = $1 AND bot_id = $2
RETURNING id, bot_id, key_hash, key_prefix, label, allowed_origins, created_at, revoked_at;
