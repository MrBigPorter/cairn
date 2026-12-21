-- Identity baseline: platform identity tables and the IM participant projection.
-- Platform identity owns apps, api_keys, app_identity_sources, accounts,
-- external_identities, and principals. The IM module owns participants.

-- Application tenant; all gateway data is scoped by app_id.
CREATE TABLE apps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL,
    name text NOT NULL,
    status text NOT NULL DEFAULT 'ACTIVE',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT apps_code_uq UNIQUE (code),
    CONSTRAINT apps_code_slug_chk CHECK (code ~ '^[a-z0-9][a-z0-9_-]{0,63}$'),
    CONSTRAINT apps_name_chk CHECK (char_length(name) BETWEEN 1 AND 200 AND name = btrim(name)),
    CONSTRAINT apps_status_chk CHECK (status IN ('ACTIVE', 'DISABLED'))
);

-- Per-app API credentials with hashed secrets, scopes, and revocation state.
CREATE TABLE api_keys (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id uuid NOT NULL REFERENCES apps(id) ON DELETE RESTRICT,
    name text NOT NULL,
    key_prefix text NOT NULL,
    key_hash bytea NOT NULL,
    scopes text[] NOT NULL,
    status text NOT NULL DEFAULT 'ACTIVE',
    last_used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    CONSTRAINT api_keys_app_name_uq UNIQUE (app_id, name),
    CONSTRAINT api_keys_key_prefix_uq UNIQUE (key_prefix),
    CONSTRAINT api_keys_name_chk CHECK (char_length(name) BETWEEN 1 AND 100 AND name = btrim(name)),
    CONSTRAINT api_keys_key_prefix_chk CHECK (key_prefix ~ '^[a-z0-9]{4,32}$'),
    CONSTRAINT api_keys_key_hash_len_chk CHECK (octet_length(key_hash) = 32),
    CONSTRAINT api_keys_scopes_chk CHECK (
        cardinality(scopes) > 0
        AND array_position(scopes, NULL) IS NULL
        AND scopes <@ ARRAY['im']::text[]
    ),
    CONSTRAINT api_keys_status_chk CHECK (status IN ('ACTIVE', 'REVOKED')),
    CONSTRAINT api_keys_revoked_pair_chk CHECK (
        (status = 'ACTIVE' AND revoked_at IS NULL)
        OR (status = 'REVOKED' AND revoked_at IS NOT NULL)
    )
);

CREATE INDEX idx_api_keys_app_status ON api_keys (app_id, status);

-- Allowed external identity issuers for each app.
CREATE TABLE app_identity_sources (
    app_id uuid NOT NULL REFERENCES apps(id) ON DELETE RESTRICT,
    provider text NOT NULL,
    issuer text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT app_identity_sources_pk PRIMARY KEY (app_id, provider, issuer),
    CONSTRAINT app_identity_sources_provider_chk CHECK (provider ~ '^[a-z0-9][a-z0-9_-]{0,63}$'),
    CONSTRAINT app_identity_sources_issuer_chk CHECK (issuer ~ '^[a-z0-9][a-z0-9_-]{0,63}$')
);

-- Global platform account that can own external identities.
CREATE TABLE accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    status text NOT NULL DEFAULT 'ACTIVE',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT accounts_status_chk CHECK (status IN ('ACTIVE', 'DISABLED'))
);

-- Mapping from an external login identity to a platform account.
CREATE TABLE external_identities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    provider text NOT NULL,
    issuer text NOT NULL,
    subject text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT external_identities_identity_uq UNIQUE (provider, issuer, subject),
    CONSTRAINT external_identities_provider_chk CHECK (provider ~ '^[a-z0-9][a-z0-9_-]{0,63}$'),
    CONSTRAINT external_identities_issuer_chk CHECK (issuer ~ '^[a-z0-9][a-z0-9_-]{0,63}$'),
    CONSTRAINT external_identities_subject_chk CHECK (
        char_length(subject) BETWEEN 1 AND 255
        AND subject = btrim(subject)
        AND subject !~ '[[:cntrl:]]'
    )
);

CREATE INDEX idx_external_identities_account_id ON external_identities (account_id);

-- App-scoped actor (human, bot, agent, operator, service) used for auth and ownership.
CREATE TABLE principals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id uuid NOT NULL REFERENCES apps(id) ON DELETE RESTRICT,
    account_id uuid REFERENCES accounts(id) ON DELETE RESTRICT,
    principal_type text NOT NULL,
    display_name text,
    avatar_url text,
    status text NOT NULL DEFAULT 'ACTIVE',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT principals_id_app_uq UNIQUE (id, app_id),
    CONSTRAINT principals_principal_type_chk CHECK (
        principal_type IN ('HUMAN', 'BOT', 'AGENT', 'OPERATOR', 'SERVICE')
    ),
    CONSTRAINT principals_status_chk CHECK (status IN ('ACTIVE', 'DISABLED')),
    CONSTRAINT principals_account_required_chk CHECK (
        principal_type NOT IN ('HUMAN', 'OPERATOR') OR account_id IS NOT NULL
    ),
    CONSTRAINT principals_display_name_chk CHECK (
        display_name IS NULL OR char_length(display_name) BETWEEN 1 AND 255
    ),
    CONSTRAINT principals_avatar_url_chk CHECK (
        avatar_url IS NULL OR char_length(avatar_url) BETWEEN 1 AND 2048
    )
);

CREATE UNIQUE INDEX uq_principals_app_account
    ON principals (app_id, account_id)
    WHERE account_id IS NOT NULL;
CREATE INDEX idx_principals_app_status ON principals (app_id, status);

-- IM-facing projection of a principal, owned by the IM module.
CREATE TABLE participants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id uuid NOT NULL REFERENCES apps(id) ON DELETE RESTRICT,
    principal_id uuid NOT NULL,
    participant_type text NOT NULL,
    status text NOT NULL DEFAULT 'ACTIVE',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT participants_principal_uq UNIQUE (principal_id),
    CONSTRAINT participants_principal_app_fk
        FOREIGN KEY (principal_id, app_id)
        REFERENCES principals(id, app_id)
        ON DELETE RESTRICT,
    CONSTRAINT participants_participant_type_chk CHECK (
        participant_type IN ('HUMAN', 'BOT', 'AGENT', 'OPERATOR', 'SERVICE')
    ),
    CONSTRAINT participants_status_chk CHECK (status IN ('ACTIVE', 'DISABLED'))
);

CREATE INDEX idx_participants_app_status ON participants (app_id, status);

-- The runtime role gets DML only. Migrations remain owned by the migrator role.
-- DELETE is limited to accounts (concurrent-exchange cleanup); every other
-- identity table is append/update only so audit-bearing rows cannot be erased.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime') THEN
        RAISE EXCEPTION 'cairn_runtime role is required before applying identity baseline migration';
    END IF;
    EXECUTE 'GRANT SELECT, INSERT, UPDATE ON TABLE
        public.apps,
        public.api_keys,
        public.app_identity_sources,
        public.accounts,
        public.external_identities,
        public.principals,
        public.participants
        TO cairn_runtime';
    EXECUTE 'GRANT DELETE ON TABLE public.accounts TO cairn_runtime';
    EXECUTE 'REVOKE DELETE ON TABLE
        public.apps,
        public.api_keys,
        public.app_identity_sources,
        public.external_identities,
        public.principals,
        public.participants
        FROM cairn_runtime';
    EXECUTE 'REVOKE CREATE ON SCHEMA public FROM cairn_runtime';
END
$$;
