CREATE TABLE query_cache (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id     UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    embedding  vector(768) NOT NULL,
    reply      TEXT NOT NULL,
    sources    JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_query_cache_bot_id ON query_cache(bot_id);
