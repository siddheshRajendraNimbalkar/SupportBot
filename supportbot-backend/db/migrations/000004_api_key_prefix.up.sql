ALTER TABLE api_keys
    ADD COLUMN key_prefix TEXT;
UPDATE api_keys
SET key_prefix = 'sk_' || substr(key_hash, 1, 8)
WHERE key_prefix IS NULL;
ALTER TABLE api_keys
    ALTER COLUMN key_prefix SET NOT NULL,
    ALTER COLUMN key_prefix SET DEFAULT '';
