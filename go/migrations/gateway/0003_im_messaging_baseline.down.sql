-- Reverse the B2 IM messaging baseline: revoke runtime grants, then drop
-- tables in reverse dependency order.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE
            public.message_idempotency,
            public.messages,
            public.conversation_sequences,
            public.conversation_members,
            public.conversations
            FROM cairn_runtime';
    END IF;
END
$$;

DROP TABLE IF EXISTS message_idempotency;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversation_sequences;
DROP TABLE IF EXISTS conversation_members;
DROP TABLE IF EXISTS conversations;
ALTER TABLE IF EXISTS participants
    DROP CONSTRAINT IF EXISTS participants_id_app_uq;
