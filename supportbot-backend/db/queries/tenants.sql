-- name: CreateTenant :one
INSERT INTO tenants (name)
VALUES ($1)
RETURNING id, name, created_at;

-- name: GetTenant :one
SELECT id, name, created_at
FROM tenants
WHERE id = $1;

-- name: ListTenants :many
SELECT id, name, created_at
FROM tenants
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;
