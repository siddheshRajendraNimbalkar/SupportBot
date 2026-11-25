ALTER TABLE bots
    ADD COLUMN description TEXT NOT NULL DEFAULT '',
    ADD COLUMN status TEXT NOT NULL DEFAULT 'ready',
    ADD CONSTRAINT bots_status_check CHECK (status IN ('ready', 'pending', 'failed'));

ALTER TABLE bot_configs
    ADD COLUMN bot_name TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_bots_tenant_created ON bots(tenant_id, created_at DESC);
