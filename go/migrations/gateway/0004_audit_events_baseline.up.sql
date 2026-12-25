-- Baseline append-only audit event storage owned by the audit module.
-- Runs in one migration transaction: any failure rolls back every statement
-- and leaves schema_migrations dirty for explicit recovery. The runtime role
-- receives SELECT and INSERT only; UPDATE, DELETE, and TRUNCATE are denied.

CREATE TABLE audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id uuid NOT NULL,
    event_type text NOT NULL,
    actor_principal_id uuid,
    actor_principal_type text,
    request_id text,
    resource_type text NOT NULL,
    resource_id uuid,
    metadata jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT audit_events_app_fk
        FOREIGN KEY (app_id) REFERENCES apps(id) ON DELETE RESTRICT,
    CONSTRAINT audit_events_event_type_chk CHECK (
        char_length(event_type) BETWEEN 1 AND 128
        AND event_type = btrim(event_type)
        AND event_type !~ '[[:cntrl:]]'
    ),
    CONSTRAINT audit_events_actor_pair_chk CHECK (
        (actor_principal_id IS NULL) = (actor_principal_type IS NULL)
    ),
    CONSTRAINT audit_events_actor_principal_type_chk CHECK (
        actor_principal_type IS NULL
        OR actor_principal_type IN ('HUMAN', 'BOT', 'AGENT', 'OPERATOR', 'SERVICE')
    ),
    CONSTRAINT audit_events_request_id_chk CHECK (
        request_id IS NULL OR (
            char_length(request_id) BETWEEN 1 AND 128
            AND request_id = btrim(request_id)
            AND request_id !~ '[[:cntrl:]]'
        )
    ),
    CONSTRAINT audit_events_resource_type_chk CHECK (
        char_length(resource_type) BETWEEN 1 AND 128
        AND resource_type = btrim(resource_type)
        AND resource_type !~ '[[:cntrl:]]'
    ),
    CONSTRAINT audit_events_metadata_object_chk CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX idx_audit_events_app_created
    ON audit_events (app_id, created_at DESC);

CREATE INDEX idx_audit_events_app_event_type_created
    ON audit_events (app_id, event_type, created_at DESC);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime') THEN
        RAISE EXCEPTION 'cairn_runtime role is required before applying audit events baseline migration';
    END IF;
    EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE public.audit_events FROM cairn_runtime';
    EXECUTE 'GRANT SELECT, INSERT ON TABLE public.audit_events TO cairn_runtime';
    EXECUTE 'REVOKE UPDATE, DELETE, TRUNCATE ON TABLE public.audit_events FROM cairn_runtime';
    EXECUTE 'REVOKE CREATE ON SCHEMA public FROM cairn_runtime';
END
$$;
