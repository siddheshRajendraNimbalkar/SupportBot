-- name: CreateDocument :one
INSERT INTO documents (bot_id, filename, status)
VALUES ($1, $2, 'pending')
RETURNING id, bot_id, filename, status, error, created_at;

-- name: GetDocument :one
SELECT id, bot_id, filename, status, error, created_at
FROM documents
WHERE id = $1 AND bot_id = $2;

-- name: ListDocumentsByBot :many
SELECT id, bot_id, filename, status, error, created_at
FROM documents
WHERE bot_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateDocumentStatus :one
UPDATE documents
SET status = $3,
    error = $4
WHERE id = $1 AND bot_id = $2
RETURNING id, bot_id, filename, status, error, created_at;

-- name: DeleteDocument :exec
DELETE FROM documents
WHERE id = $1 AND bot_id = $2;

-- name: SetDocumentStoragePath :one
UPDATE documents
SET storage_path = $3
WHERE id = $1 AND bot_id = $2
RETURNING id, bot_id, filename, status, error, storage_path, attempts, started_at, completed_at, created_at;

-- name: ClaimPendingDocuments :many
UPDATE documents
SET status = 'processing',
    attempts = attempts + 1,
    started_at = NOW(),
    error = NULL
WHERE id IN (
    SELECT id FROM documents
    WHERE status = 'pending'
    ORDER BY created_at
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
RETURNING id, bot_id, filename, status, error, storage_path, attempts, started_at, completed_at, created_at;

-- name: MarkDocumentReady :one
UPDATE documents
SET status = 'ready',
    error = NULL,
    completed_at = NOW()
WHERE id = $1 AND bot_id = $2
RETURNING id, bot_id, filename, status, error, storage_path, attempts, started_at, completed_at, created_at;

-- name: MarkDocumentFailed :one
UPDATE documents
SET status = 'failed',
    error = $3,
    completed_at = NOW()
WHERE id = $1 AND bot_id = $2
RETURNING id, bot_id, filename, status, error, storage_path, attempts, started_at, completed_at, created_at;

-- name: MarkBotReady :exec
UPDATE bots
SET status = 'ready'
WHERE id = $1;
