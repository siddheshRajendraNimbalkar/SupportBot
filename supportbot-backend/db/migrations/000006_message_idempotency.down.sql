DROP INDEX IF EXISTS messages_conversation_request_role_unique;
ALTER TABLE messages
    DROP COLUMN IF EXISTS request_id;
