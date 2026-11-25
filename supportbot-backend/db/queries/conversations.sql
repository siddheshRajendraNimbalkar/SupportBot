-- name: CreateConversation :one
INSERT INTO conversations (bot_id, external_session_id)
VALUES ($1, $2)
ON CONFLICT (bot_id, external_session_id) DO UPDATE
SET external_session_id = EXCLUDED.external_session_id
RETURNING id, bot_id, external_session_id, created_at;

-- name: GetConversation :one
SELECT id, bot_id, external_session_id, created_at
FROM conversations
WHERE id = $1 AND bot_id = $2;

-- name: GetConversationBySession :one
SELECT id, bot_id, external_session_id, created_at
FROM conversations
WHERE bot_id = $1 AND external_session_id = $2;

-- name: CreateMessage :one
INSERT INTO messages (
    conversation_id, role, content, reply_type, top_score, sources, config_version, request_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, conversation_id, role, content, reply_type, top_score,
          sources, config_version, request_id, created_at;

-- name: CreateIdempotentMessage :exec
INSERT INTO messages (
    conversation_id, role, content, reply_type, top_score, sources, config_version, request_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (conversation_id, request_id, role) WHERE request_id IS NOT NULL DO NOTHING;

-- name: ListMessages :many
SELECT id, conversation_id, role, content, reply_type, top_score,
       sources, config_version, created_at
FROM messages
WHERE conversation_id = $1
ORDER BY created_at ASC
LIMIT $2 OFFSET $3;

-- name: ListRecentMessages :many
SELECT id, conversation_id, role, content, reply_type, top_score,
       sources, config_version, created_at
FROM messages
WHERE conversation_id = $1
ORDER BY created_at DESC
LIMIT $2;

-- name: ListConversationsByBot :many
SELECT id, bot_id, external_session_id, created_at
FROM conversations
WHERE bot_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;
