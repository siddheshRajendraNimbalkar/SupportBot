ALTER TABLE chunks
    DROP CONSTRAINT IF EXISTS chunks_bot_document_consistency,
    DROP CONSTRAINT IF EXISTS chunks_document_bot_fkey,
    ADD CONSTRAINT chunks_document_id_fkey
        FOREIGN KEY (document_id)
        REFERENCES documents(id)
        ON DELETE CASCADE;

DROP INDEX IF EXISTS documents_id_bot_unique;
