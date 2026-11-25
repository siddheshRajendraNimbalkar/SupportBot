DROP INDEX IF EXISTS idx_documents_pending;
ALTER TABLE documents
    DROP COLUMN IF EXISTS completed_at,
    DROP COLUMN IF EXISTS started_at,
    DROP COLUMN IF EXISTS attempts,
    DROP COLUMN IF EXISTS storage_path;
