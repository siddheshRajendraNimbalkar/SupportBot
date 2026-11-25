package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	pgvector "github.com/pgvector/pgvector-go"
)

const insertQueryCache = `-- name: InsertQueryCache :exec
INSERT INTO query_cache (bot_id, embedding, reply, sources, config_version)
VALUES ($1, $2::vector, $3, $4, $5)
`

func (q *Queries) InsertQueryCache(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, reply string, sources []byte, configVersion int32) error {
	_, err := q.db.Exec(ctx, insertQueryCache, botID, embedding, reply, sources, configVersion)
	return err
}

const searchQueryCache = `-- name: SearchQueryCache :one
SELECT reply, sources,
       (1 - (embedding <=> $1::vector))::float8 AS similarity
FROM query_cache
WHERE bot_id = $2
  AND config_version = $3
  AND created_at >= $4
ORDER BY embedding <=> $1::vector
LIMIT 1
`

type SearchQueryCacheRow struct {
	Reply      string  `json:"reply"`
	Sources    []byte  `json:"sources"`
	Similarity float64 `json:"similarity"`
}

func (q *Queries) SearchQueryCache(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, configVersion int32, notBefore time.Time) (SearchQueryCacheRow, error) {
	row := q.db.QueryRow(ctx, searchQueryCache, embedding, botID, configVersion, notBefore)
	var i SearchQueryCacheRow
	err := row.Scan(&i.Reply, &i.Sources, &i.Similarity)
	return i, err
}

const pruneQueryCache = `-- name: PruneQueryCache :exec
DELETE FROM query_cache
WHERE bot_id = $1
  AND (config_version <> $2 OR created_at < $3)
`

func (q *Queries) PruneQueryCache(ctx context.Context, botID pgtype.UUID, configVersion int32, notBefore time.Time) error {
	_, err := q.db.Exec(ctx, pruneQueryCache, botID, configVersion, notBefore)
	return err
}

const purgeQueryCacheByBot = `-- name: PurgeQueryCacheByBot :exec
DELETE FROM query_cache WHERE bot_id = $1
`

func (q *Queries) PurgeQueryCacheByBot(ctx context.Context, botID pgtype.UUID) error {
	_, err := q.db.Exec(ctx, purgeQueryCacheByBot, botID)
	return err
}
