DROP INDEX IF EXISTS idx_query_cache_bot_created;
ALTER TABLE query_cache DROP COLUMN IF EXISTS config_version;
