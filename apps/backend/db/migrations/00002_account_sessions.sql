-- +goose Up
CREATE TABLE accounts (
    id uuid PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (email <> '' AND email = lower(btrim(email))),
    display_name text NOT NULL CHECK (btrim(display_name) <> ''),
    avatar_url text,
    role text NOT NULL CHECK (role IN ('member', 'business', 'admin')),
    status text NOT NULL CHECK (status IN ('pending_activation', 'active', 'suspended')),
    password_hash text CHECK (password_hash IS NULL OR btrim(password_hash) <> ''),
    activated_at timestamptz,
    interest_tags text[] NOT NULL DEFAULT '{}' CHECK (array_position(interest_tags, NULL) IS NULL),
    matching_opted_in_at timestamptz,
    auth_version bigint NOT NULL DEFAULT 1 CHECK (auth_version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    search_document tsvector NOT NULL,
    CONSTRAINT accounts_activation_state CHECK (
        (activated_at IS NULL AND password_hash IS NULL AND role <> 'admin' AND status <> 'active')
        OR
        (activated_at IS NOT NULL AND status <> 'pending_activation' AND (role = 'member' OR password_hash IS NOT NULL))
    ),
    CONSTRAINT accounts_member_profile CHECK (
        role = 'member' OR (cardinality(interest_tags) = 0 AND matching_opted_in_at IS NULL)
    )
);

CREATE TRIGGER accounts_search_document_update
    BEFORE INSERT OR UPDATE ON accounts
    FOR EACH ROW EXECUTE FUNCTION tsvector_update_trigger(search_document, 'pg_catalog.simple', display_name, email);

CREATE INDEX accounts_search_idx ON accounts USING gin (search_document);

CREATE TABLE refresh_grants (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES accounts (id),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);

CREATE INDEX refresh_grants_account_idx ON refresh_grants (account_id);

CREATE TABLE refresh_tokens (
    token_digest bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    grant_id uuid NOT NULL REFERENCES refresh_grants (id),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz
);

CREATE INDEX refresh_tokens_grant_idx ON refresh_tokens (grant_id);
CREATE UNIQUE INDEX refresh_tokens_unconsumed_grant_idx ON refresh_tokens (grant_id) WHERE consumed_at IS NULL;

-- +goose Down
LOCK TABLE accounts, refresh_grants, refresh_tokens IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM accounts) THEN
        RAISE EXCEPTION 'account schema contains data; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE refresh_tokens;
DROP TABLE refresh_grants;
DROP TABLE accounts;
