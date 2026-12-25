-- Reverse the audit events baseline: revoke runtime grants before dropping
-- the append-only table.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE public.audit_events FROM cairn_runtime';
    END IF;
END
$$;

DROP TABLE IF EXISTS audit_events;
