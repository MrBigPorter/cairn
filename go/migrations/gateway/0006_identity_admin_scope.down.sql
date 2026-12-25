-- Restore the original identity API key scope allowlist.
-- API keys whose only scope is im_admin cannot satisfy the B1 allowlist and
-- were unusable on protected routes; remove them before narrowing scopes.
DELETE FROM api_keys
WHERE scopes @> ARRAY['im_admin']::text[]
  AND NOT scopes @> ARRAY['im']::text[];

UPDATE api_keys
SET scopes = array_remove(scopes, 'im_admin')
WHERE scopes @> ARRAY['im_admin']::text[];

ALTER TABLE api_keys
    DROP CONSTRAINT api_keys_scopes_chk;

ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_scopes_chk CHECK (
        cardinality(scopes) > 0
        AND array_position(scopes, NULL) IS NULL
        AND scopes <@ ARRAY['im']::text[]
    );
