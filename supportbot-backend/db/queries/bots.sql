-- name: CreateBot :one
INSERT INTO bots (tenant_id, name, description, status)
VALUES ($1, $2, $3, $4)
RETURNING id, tenant_id, name, description, status, created_at;

-- name: GetBot :one
SELECT id, tenant_id, name, description, status, created_at
FROM bots
WHERE id = $1 AND tenant_id = $2;

-- name: GetBotByID :one
SELECT id, tenant_id, name, description, status, created_at
FROM bots
WHERE id = $1;

-- name: ListBotsByTenant :many
SELECT id, tenant_id, name, description, status, created_at
FROM bots
WHERE tenant_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: DeleteBot :exec
DELETE FROM bots
WHERE id = $1 AND tenant_id = $2;

-- name: UpdateBot :one
UPDATE bots
SET name = COALESCE(sqlc.narg(name), name),
    description = COALESCE(sqlc.narg(description), description),
    status = COALESCE(sqlc.narg(status), status)
WHERE id = sqlc.arg(id) AND tenant_id = sqlc.arg(tenant_id)
RETURNING id, tenant_id, name, description, status, created_at;
