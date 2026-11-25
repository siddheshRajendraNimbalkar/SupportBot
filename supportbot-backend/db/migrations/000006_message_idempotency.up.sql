ALTER TABLE messages
    ADD COLUMN request_id TEXT;

CREATE UNIQUE INDEX messages_conversation_request_role_unique
    ON messages(conversation_id, request_id, role)
    WHERE request_id IS NOT NULL;
