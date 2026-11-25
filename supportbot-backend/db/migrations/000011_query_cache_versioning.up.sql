-- Cached answers are only valid for the bot configuration they were generated
-- under. Track that version so a config change invalidates them automatically.
ALTER TABLE query_cache ADD COLUMN config_version INTEGER NOT NULL DEFAULT 0;

-- Rows written before versioning cannot be attributed to a config version and
-- may already be stale, so start from a clean cache.
DELETE FROM query_cache;

-- Supports the per-bot TTL filter and the prune-on-insert cleanup. The vector
-- search itself stays an exact scan within one bot: an ANN (HNSW) index
-- post-filters by bot_id and could return false misses in a multi-tenant table.
CREATE INDEX idx_query_cache_bot_created ON query_cache(bot_id, created_at);
