-- Baseline IM capability policy storage: immutable version snapshots and a
-- per-app current version pointer. Owned by the IM module and isolated by
-- app_id. Runs in one migration transaction: any failure rolls back every
-- statement and leaves schema_migrations dirty for explicit recovery.

CREATE TABLE im_capability_policy_versions (
    app_id uuid NOT NULL,
    version bigint NOT NULL,
    snapshot jsonb NOT NULL,
    snapshot_hash bytea NOT NULL,
    created_by_principal_id uuid,
    created_by_principal_type text,
    request_id text,
    created_at timestamptz NOT NULL,
    CONSTRAINT im_capability_policy_versions_pk PRIMARY KEY (app_id, version),
    CONSTRAINT im_capability_policy_versions_app_fk
        FOREIGN KEY (app_id) REFERENCES apps(id) ON DELETE RESTRICT,
    CONSTRAINT im_capability_policy_versions_version_chk CHECK (version >= 0),
    CONSTRAINT im_capability_policy_versions_snapshot_object_chk CHECK (
        jsonb_typeof(snapshot) = 'object'
    ),
    CONSTRAINT im_capability_policy_versions_snapshot_size_chk CHECK (
        pg_column_size(snapshot) <= 65536
    ),
    CONSTRAINT im_capability_policy_versions_snapshot_hash_len_chk CHECK (
        octet_length(snapshot_hash) = 32
    ),
    CONSTRAINT im_capability_policy_versions_actor_pair_chk CHECK (
        (
            created_by_principal_id IS NULL
            AND created_by_principal_type IS NULL
            AND request_id IS NULL
        )
        OR (
            created_by_principal_id IS NOT NULL
            AND created_by_principal_type IS NOT NULL
            AND request_id IS NOT NULL
        )
    ),
    CONSTRAINT im_capability_policy_versions_actor_type_chk CHECK (
        created_by_principal_type IS NULL
        OR created_by_principal_type IN ('HUMAN', 'BOT', 'AGENT', 'OPERATOR', 'SERVICE')
    ),
    CONSTRAINT im_capability_policy_versions_request_id_chk CHECK (
        request_id IS NULL OR (
            char_length(request_id) BETWEEN 1 AND 128
            AND request_id = btrim(request_id)
            AND request_id !~ '[[:cntrl:]]'
        )
    )
);

CREATE TABLE im_capability_policy_heads (
    app_id uuid NOT NULL,
    current_version bigint NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT im_capability_policy_heads_pk PRIMARY KEY (app_id),
    CONSTRAINT im_capability_policy_heads_app_fk
        FOREIGN KEY (app_id) REFERENCES apps(id) ON DELETE RESTRICT,
    CONSTRAINT im_capability_policy_heads_current_version_chk CHECK (current_version >= 0),
    CONSTRAINT im_capability_policy_heads_version_fk
        FOREIGN KEY (app_id, current_version)
        REFERENCES im_capability_policy_versions(app_id, version)
        ON DELETE RESTRICT
);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime') THEN
        RAISE EXCEPTION 'cairn_runtime role is required before applying IM capability policy baseline migration';
    END IF;
    EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE
        public.im_capability_policy_heads,
        public.im_capability_policy_versions
        FROM cairn_runtime';
    EXECUTE 'GRANT SELECT, INSERT ON TABLE
        public.im_capability_policy_versions
        TO cairn_runtime';
    EXECUTE 'GRANT SELECT, INSERT, UPDATE ON TABLE
        public.im_capability_policy_heads
        TO cairn_runtime';
    EXECUTE 'REVOKE UPDATE, DELETE, TRUNCATE ON TABLE
        public.im_capability_policy_versions
        FROM cairn_runtime';
    EXECUTE 'REVOKE DELETE, TRUNCATE ON TABLE
        public.im_capability_policy_heads
        FROM cairn_runtime';
    EXECUTE 'REVOKE CREATE ON SCHEMA public FROM cairn_runtime';
END
$$;
