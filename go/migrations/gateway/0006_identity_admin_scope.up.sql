-- Allow IM policy administration scope on identity API keys.
ALTER TABLE api_keys
    DROP CONSTRAINT api_keys_scopes_chk;

ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_scopes_chk CHECK (
        cardinality(scopes) > 0
        AND array_position(scopes, NULL) IS NULL
        AND scopes <@ ARRAY['im', 'im_admin']::text[]
    );
