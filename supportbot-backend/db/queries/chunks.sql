-- name: CreateChunk :one
INSERT INTO chunks (document_id, bot_id, content, page_no, embedding)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, document_id, bot_id, content, page_no, embedding;

-- name: CreateChunks :copyfrom
INSERT INTO chunks (document_id, bot_id, content, page_no, embedding)
VALUES ($1, $2, $3, $4, $5);

-- name: SearchChunksByBot :many
SELECT c.id AS chunk_id,
       c.document_id,
       d.filename,
       c.content,
       c.page_no,
       c.bot_id,
       (c.embedding <=> sqlc.arg(embedding)::vector)::float8 AS cosine_distance,
       (1 - (c.embedding <=> sqlc.arg(embedding)::vector))::float8 AS cosine_similarity
FROM chunks c
JOIN documents d ON d.id = c.document_id
WHERE c.bot_id = sqlc.arg(bot_id)
  AND d.status = 'ready'
ORDER BY c.embedding <=> sqlc.arg(embedding)::vector
LIMIT sqlc.arg(result_limit);

-- name: DeleteChunksByDocument :exec
DELETE FROM chunks
WHERE document_id = $1 AND bot_id = $2;
