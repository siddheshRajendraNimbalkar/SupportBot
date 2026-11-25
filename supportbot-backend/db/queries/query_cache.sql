-- name: InsertQueryCache :exec
INSERT INTO query_cache (bot_id, embedding, reply, sources, config_version)
VALUES (sqlc.arg(bot_id), sqlc.arg(embedding)::vector, sqlc.arg(reply), sqlc.arg(sources), sqlc.arg(config_version));

-- name: SearchQueryCache :one
SELECT reply, sources,
       (1 - (embedding <=> sqlc.arg(embedding)::vector))::float8 AS similarity
FROM query_cache
WHERE bot_id = sqlc.arg(bot_id)
  AND config_version = sqlc.arg(config_version)
  AND created_at >= sqlc.arg(not_before)
ORDER BY embedding <=> sqlc.arg(embedding)::vector
LIMIT 1;

-- name: PruneQueryCache :exec
DELETE FROM query_cache
WHERE bot_id = sqlc.arg(bot_id)
  AND (config_version <> sqlc.arg(config_version) OR created_at < sqlc.arg(not_before));

-- name: PurgeQueryCacheByBot :exec
DELETE FROM query_cache WHERE bot_id = sqlc.arg(bot_id);
