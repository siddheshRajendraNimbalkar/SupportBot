ALTER TABLE documents
    ADD COLUMN storage_path TEXT,
    ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN started_at TIMESTAMPTZ,
    ADD COLUMN completed_at TIMESTAMPTZ,
    ADD CONSTRAINT documents_attempts_check CHECK (attempts >= 0);

CREATE INDEX idx_documents_pending ON documents(status, created_at)
    WHERE status IN ('pending', 'failed');
