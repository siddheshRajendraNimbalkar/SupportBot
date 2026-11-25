CREATE UNIQUE INDEX IF NOT EXISTS documents_id_bot_unique
    ON documents(id, bot_id);

ALTER TABLE chunks
    DROP CONSTRAINT IF EXISTS chunks_document_id_fkey,
    ADD CONSTRAINT chunks_document_bot_fkey
        FOREIGN KEY (document_id, bot_id)
        REFERENCES documents(id, bot_id)
        ON DELETE CASCADE;

ALTER TABLE chunks
    ADD CONSTRAINT chunks_bot_document_consistency
        CHECK (document_id IS NOT NULL AND bot_id IS NOT NULL);
