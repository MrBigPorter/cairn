-- Reverse the IM capability policy baseline: revoke runtime grants, then drop
-- the current pointer table before the immutable version table.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE
            public.im_capability_policy_heads,
            public.im_capability_policy_versions
            FROM cairn_runtime';
    END IF;
END
$$;

DROP TABLE IF EXISTS im_capability_policy_heads;
DROP TABLE IF EXISTS im_capability_policy_versions;
