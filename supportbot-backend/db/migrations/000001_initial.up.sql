CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "vector";

CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE bots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_bots_tenant_id ON bots(tenant_id);

CREATE TABLE bot_configs (
    bot_id UUID PRIMARY KEY REFERENCES bots(id) ON DELETE CASCADE,
    company_name TEXT NOT NULL DEFAULT '',
    greeting TEXT NOT NULL DEFAULT '',
    tone TEXT NOT NULL DEFAULT '',
    style_notes TEXT NOT NULL DEFAULT '',
    response_rules TEXT NOT NULL DEFAULT '',
    out_of_scope_reply TEXT NOT NULL DEFAULT '',
    escalation_contact TEXT NOT NULL DEFAULT '',
    language TEXT NOT NULL DEFAULT 'en',
    similarity_threshold DOUBLE PRECISION NOT NULL DEFAULT 0.55,
    version INTEGER NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT bot_configs_similarity_threshold_check
        CHECK (similarity_threshold >= 0 AND similarity_threshold <= 1)
);

CREATE TABLE documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT documents_status_check
        CHECK (status IN ('pending', 'processing', 'ready', 'failed'))
);
CREATE INDEX idx_documents_bot_id_created_at ON documents(bot_id, created_at DESC);
CREATE INDEX idx_documents_status ON documents(status);

CREATE TABLE chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    page_no INTEGER,
    embedding VECTOR(768) NOT NULL,
    CONSTRAINT chunks_page_no_check CHECK (page_no IS NULL OR page_no >= 1)
);
CREATE INDEX idx_chunks_bot_id ON chunks(bot_id);
CREATE INDEX idx_chunks_document_id ON chunks(document_id);
CREATE INDEX idx_chunks_embedding_hnsw_cosine
    ON chunks USING hnsw (embedding vector_cosine_ops);

CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    key_hash TEXT NOT NULL,
    label TEXT NOT NULL DEFAULT '',
    allowed_origins TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    CONSTRAINT api_keys_key_hash_unique UNIQUE (key_hash)
);
CREATE INDEX idx_api_keys_bot_id ON api_keys(bot_id);

CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    external_session_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT conversations_bot_session_unique UNIQUE (bot_id, external_session_id)
);
CREATE INDEX idx_conversations_bot_id_created_at ON conversations(bot_id, created_at DESC);

CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    reply_type TEXT,
    top_score DOUBLE PRECISION,
    sources JSONB NOT NULL DEFAULT '[]'::jsonb,
    config_version INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT messages_role_check CHECK (role IN ('system', 'user', 'assistant'))
);
CREATE INDEX idx_messages_conversation_id_created_at ON messages(conversation_id, created_at DESC);
