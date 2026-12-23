-- IM messaging baseline: conversations, members, per-conversation sequence
-- allocation, immutable messages, and request idempotency records.
-- All tables belong to the IM module and are isolated by app_id.
-- Runs in one migration transaction: any failure rolls back every statement
-- and leaves schema_migrations dirty for explicit recovery. Production prefers
-- forward fixes; the down migration reverses this version in reverse order.

-- Composite key used by IM tables to keep participant references within one app.
ALTER TABLE participants
    ADD CONSTRAINT participants_id_app_uq UNIQUE (id, app_id);

-- Conversation container for DIRECT, GROUP, SUPPORT, or BUSINESS chats.
CREATE TABLE conversations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id uuid NOT NULL REFERENCES apps(id) ON DELETE RESTRICT,
    type text NOT NULL,
    status text NOT NULL DEFAULT 'ACTIVE',
    name text,
    external_ref_type text,
    external_ref_id text,
    direct_a_participant_id uuid,
    direct_b_participant_id uuid,
    is_mute_all boolean NOT NULL DEFAULT false,
    created_by_participant_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversations_app_id_id_uq UNIQUE (app_id, id),
    CONSTRAINT conversations_direct_a_participant_fk
        FOREIGN KEY (direct_a_participant_id, app_id)
        REFERENCES participants(id, app_id)
        ON DELETE RESTRICT,
    CONSTRAINT conversations_direct_b_participant_fk
        FOREIGN KEY (direct_b_participant_id, app_id)
        REFERENCES participants(id, app_id)
        ON DELETE RESTRICT,
    CONSTRAINT conversations_created_by_participant_fk
        FOREIGN KEY (created_by_participant_id, app_id)
        REFERENCES participants(id, app_id)
        ON DELETE RESTRICT,
    CONSTRAINT conversations_type_chk CHECK (type IN ('DIRECT', 'GROUP', 'SUPPORT', 'BUSINESS')),
    CONSTRAINT conversations_status_chk CHECK (status IN ('ACTIVE', 'ARCHIVED')),
    CONSTRAINT conversations_name_chk CHECK (
        name IS NULL OR (
            char_length(name) BETWEEN 1 AND 128
            AND name = btrim(name)
            AND name !~ '[[:cntrl:]]'
        )
    ),
    CONSTRAINT conversations_external_ref_pair_chk CHECK (
        (type = 'BUSINESS' AND external_ref_type IS NOT NULL AND external_ref_id IS NOT NULL)
        OR (type <> 'BUSINESS' AND external_ref_type IS NULL AND external_ref_id IS NULL)
    ),
    CONSTRAINT conversations_external_ref_type_chk CHECK (
        external_ref_type IS NULL OR (
            char_length(external_ref_type) BETWEEN 1 AND 64
            AND external_ref_type = btrim(external_ref_type)
            AND external_ref_type !~ '[[:cntrl:]]'
        )
    ),
    CONSTRAINT conversations_external_ref_id_chk CHECK (
        external_ref_id IS NULL OR (
            char_length(external_ref_id) BETWEEN 1 AND 255
            AND external_ref_id = btrim(external_ref_id)
            AND external_ref_id !~ '[[:cntrl:]]'
        )
    ),
    CONSTRAINT conversations_direct_pair_chk CHECK (
        (
            type = 'DIRECT'
            AND direct_a_participant_id IS NOT NULL
            AND direct_b_participant_id IS NOT NULL
            AND direct_a_participant_id < direct_b_participant_id
        )
        OR (
            type <> 'DIRECT'
            AND direct_a_participant_id IS NULL
            AND direct_b_participant_id IS NULL
        )
    )
);

CREATE UNIQUE INDEX uq_conversations_active_direct
    ON conversations (app_id, direct_a_participant_id, direct_b_participant_id)
    WHERE type = 'DIRECT' AND status = 'ACTIVE';

-- Membership, role, and mute state of a participant in a conversation.
CREATE TABLE conversation_members (
    conversation_id uuid NOT NULL,
    participant_id uuid NOT NULL,
    app_id uuid NOT NULL,
    role text NOT NULL DEFAULT 'MEMBER',
    muted_until timestamptz,
    joined_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversation_members_pk PRIMARY KEY (conversation_id, participant_id),
    CONSTRAINT conversation_members_conversation_fk
        FOREIGN KEY (app_id, conversation_id)
        REFERENCES conversations(app_id, id)
        ON DELETE RESTRICT,
    CONSTRAINT conversation_members_participant_fk
        FOREIGN KEY (participant_id, app_id)
        REFERENCES participants(id, app_id)
        ON DELETE RESTRICT,
    CONSTRAINT conversation_members_role_chk CHECK (role IN ('OWNER', 'ADMIN', 'MEMBER'))
);

CREATE INDEX idx_conversation_members_app_participant
    ON conversation_members (app_id, participant_id, conversation_id);

-- Per-conversation message sequence counter and last activity time.
CREATE TABLE conversation_sequences (
    conversation_id uuid PRIMARY KEY,
    app_id uuid NOT NULL,
    last_seq bigint NOT NULL DEFAULT 0,
    last_activity_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversation_sequences_conversation_fk
        FOREIGN KEY (app_id, conversation_id)
        REFERENCES conversations(app_id, id)
        ON DELETE RESTRICT,
    CONSTRAINT conversation_sequences_last_seq_chk CHECK (last_seq >= 0)
);

CREATE INDEX idx_conversation_sequences_app_activity
    ON conversation_sequences (app_id, last_activity_at DESC, conversation_id DESC);

-- Immutable conversation messages with per-conversation monotonic seq.
CREATE TABLE messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    seq bigint NOT NULL,
    sender_participant_id uuid,
    type text NOT NULL,
    content text NOT NULL,
    meta jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT messages_conversation_seq_uq UNIQUE (conversation_id, seq),
    CONSTRAINT messages_app_id_id_uq UNIQUE (app_id, id),
    CONSTRAINT messages_conversation_fk
        FOREIGN KEY (app_id, conversation_id)
        REFERENCES conversations(app_id, id)
        ON DELETE RESTRICT,
    CONSTRAINT messages_sender_member_fk
        FOREIGN KEY (conversation_id, sender_participant_id)
        REFERENCES conversation_members(conversation_id, participant_id)
        ON DELETE RESTRICT,
    CONSTRAINT messages_seq_chk CHECK (seq > 0),
    CONSTRAINT messages_type_chk CHECK (
        type IN ('TEXT', 'IMAGE', 'AUDIO', 'VIDEO', 'FILE', 'LOCATION', 'SYSTEM')
    ),
    CONSTRAINT messages_sender_type_chk CHECK (
        (type = 'SYSTEM' AND sender_participant_id IS NULL)
        OR (type <> 'SYSTEM' AND sender_participant_id IS NOT NULL)
    ),
    CONSTRAINT messages_content_chk CHECK (
        octet_length(content) BETWEEN 1 AND
        CASE WHEN type IN ('TEXT', 'SYSTEM') THEN 65536 ELSE 2048 END
        AND (
            type IN ('TEXT', 'SYSTEM')
            OR content !~ '[[:cntrl:]]'
        )
    ),
    CONSTRAINT messages_meta_chk CHECK (
        -- 8192 canonical JSON bytes plus headroom for spaces added by jsonb::text reserialization.
        octet_length(meta::text) <= 8256
        AND CASE
            WHEN jsonb_typeof(meta) <> 'object' THEN false
            WHEN type IN ('TEXT', 'SYSTEM') THEN meta = '{}'::jsonb
            WHEN type = 'IMAGE' THEN
                meta ?& ARRAY['width', 'height']::text[]
                AND meta - ARRAY['width', 'height']::text[] = '{}'::jsonb
                AND jsonb_typeof(meta->'width') = 'number'
                AND CASE
                    WHEN (meta->>'width') ~ '^[1-9][0-9]{0,18}$'
                    THEN (meta->>'width')::numeric <= 9223372036854775807
                    ELSE false
                END
                AND jsonb_typeof(meta->'height') = 'number'
                AND CASE
                    WHEN (meta->>'height') ~ '^[1-9][0-9]{0,18}$'
                    THEN (meta->>'height')::numeric <= 9223372036854775807
                    ELSE false
                END
            WHEN type = 'AUDIO' THEN
                meta ?& ARRAY['duration_ms']::text[]
                AND meta - ARRAY['duration_ms']::text[] = '{}'::jsonb
                AND jsonb_typeof(meta->'duration_ms') = 'number'
                AND CASE
                    WHEN (meta->>'duration_ms') ~ '^[1-9][0-9]{0,18}$'
                    THEN (meta->>'duration_ms')::numeric <= 9223372036854775807
                    ELSE false
                END
            WHEN type = 'VIDEO' THEN
                meta ?& ARRAY['width', 'height', 'duration_ms']::text[]
                AND meta - ARRAY['width', 'height', 'duration_ms']::text[] = '{}'::jsonb
                AND jsonb_typeof(meta->'width') = 'number'
                AND CASE
                    WHEN (meta->>'width') ~ '^[1-9][0-9]{0,18}$'
                    THEN (meta->>'width')::numeric <= 9223372036854775807
                    ELSE false
                END
                AND jsonb_typeof(meta->'height') = 'number'
                AND CASE
                    WHEN (meta->>'height') ~ '^[1-9][0-9]{0,18}$'
                    THEN (meta->>'height')::numeric <= 9223372036854775807
                    ELSE false
                END
                AND jsonb_typeof(meta->'duration_ms') = 'number'
                AND CASE
                    WHEN (meta->>'duration_ms') ~ '^[1-9][0-9]{0,18}$'
                    THEN (meta->>'duration_ms')::numeric <= 9223372036854775807
                    ELSE false
                END
            WHEN type = 'FILE' THEN
                meta ?& ARRAY['file_name', 'size_bytes']::text[]
                AND meta - ARRAY['file_name', 'size_bytes']::text[] = '{}'::jsonb
                AND jsonb_typeof(meta->'file_name') = 'string'
                AND char_length(meta->>'file_name') BETWEEN 1 AND 8192
                AND (meta->>'file_name') = btrim(meta->>'file_name')
                AND (meta->>'file_name') !~ '[[:cntrl:]]'
                AND jsonb_typeof(meta->'size_bytes') = 'number'
                AND CASE
                    WHEN (meta->>'size_bytes') ~ '^[1-9][0-9]{0,18}$'
                    THEN (meta->>'size_bytes')::numeric <= 9223372036854775807
                    ELSE false
                END
            WHEN type = 'LOCATION' THEN
                meta ?& ARRAY['latitude', 'longitude']::text[]
                AND meta - ARRAY['latitude', 'longitude']::text[] = '{}'::jsonb
                AND jsonb_typeof(meta->'latitude') = 'number'
                AND CASE
                    WHEN jsonb_typeof(meta->'latitude') = 'number'
                    THEN (meta->>'latitude')::numeric BETWEEN -90 AND 90
                    ELSE false
                END
                AND jsonb_typeof(meta->'longitude') = 'number'
                AND CASE
                    WHEN jsonb_typeof(meta->'longitude') = 'number'
                    THEN (meta->>'longitude')::numeric BETWEEN -180 AND 180
                    ELSE false
                END
            ELSE false
        END
    )
);

-- Idempotency records linking a hashed request key to its created message.
CREATE TABLE message_idempotency (
    app_id uuid NOT NULL,
    principal_id uuid NOT NULL,
    operation text NOT NULL,
    idempotency_key_hash bytea NOT NULL,
    request_hash bytea NOT NULL,
    message_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT message_idempotency_pk
        PRIMARY KEY (app_id, principal_id, operation, idempotency_key_hash),
    CONSTRAINT message_idempotency_message_id_uq UNIQUE (message_id),
    CONSTRAINT message_idempotency_message_fk
        FOREIGN KEY (app_id, message_id)
        REFERENCES messages(app_id, id)
        ON DELETE RESTRICT
        DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT message_idempotency_principal_app_fk
        FOREIGN KEY (principal_id, app_id)
        REFERENCES principals(id, app_id)
        ON DELETE RESTRICT,
    CONSTRAINT message_idempotency_operation_chk CHECK (
        char_length(operation) BETWEEN 1 AND 64 AND operation = btrim(operation)
    ),
    CONSTRAINT message_idempotency_key_hash_len_chk CHECK (octet_length(idempotency_key_hash) = 32),
    CONSTRAINT message_idempotency_request_hash_len_chk CHECK (octet_length(request_hash) = 32)
);

-- The runtime role gets minimal DML only. Messages and idempotency records are
-- append-only; the other messaging tables allow update, never delete.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime') THEN
        RAISE EXCEPTION 'cairn_runtime role is required before applying IM messaging baseline migration';
    END IF;
    EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE
        public.conversations,
        public.conversation_members,
        public.conversation_sequences,
        public.messages,
        public.message_idempotency
        FROM cairn_runtime';
    EXECUTE 'GRANT SELECT, INSERT, UPDATE ON TABLE
        public.conversations,
        public.conversation_members,
        public.conversation_sequences
        TO cairn_runtime';
    EXECUTE 'GRANT SELECT, INSERT ON TABLE
        public.messages,
        public.message_idempotency
        TO cairn_runtime';
    EXECUTE 'REVOKE UPDATE, DELETE ON TABLE
        public.messages,
        public.message_idempotency
        FROM cairn_runtime';
    EXECUTE 'REVOKE DELETE ON TABLE
        public.conversations,
        public.conversation_members,
        public.conversation_sequences
        FROM cairn_runtime';
    EXECUTE 'REVOKE CREATE ON SCHEMA public FROM cairn_runtime';
END
$$;
