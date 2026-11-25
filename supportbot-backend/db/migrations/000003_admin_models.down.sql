DROP INDEX IF EXISTS idx_bots_tenant_created;

ALTER TABLE bot_configs
    DROP COLUMN IF EXISTS bot_name;

ALTER TABLE bots
    DROP CONSTRAINT IF EXISTS bots_status_check,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS description;
